package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/swiss"
)

// The qualifier tournament (Phase 6 steps 1-2): Swiss, team against team,
// three tables best of two per match. Results are reported by both teams;
// equal reports confirm, different ones are a conflict an admin resolves.

const GamesPerMatch = 6

var (
	ErrNoTournament         = errors.New("no such tournament")
	ErrTournamentStarted    = errors.New("tournament has started")
	ErrTournamentNotRunning = errors.New("tournament isn't running")
	ErrRoundOpen            = errors.New("the current round has unconfirmed results")
	ErrAllRoundsPlayed      = errors.New("all rounds are played")
	ErrTooFewEntrants       = errors.New("fewer than two teams to pair")
	ErrRoundsBelowPlayed    = errors.New("fewer rounds than already started")
	ErrNoParticipant        = errors.New("no such participant")
	ErrNoPairing            = errors.New("no such pairing")
	ErrPairingConfirmed     = errors.New("the pairing's result is confirmed")
	ErrNotCurrentRound      = errors.New("the pairing isn't in the current round")
	ErrBadPairings          = errors.New("pairings don't pair every active team exactly once")
	ErrPairingsPlayed       = errors.New("the round has results already")
	ErrBadResult            = errors.New("not a possible result")
)

type TournamentSettings struct {
	SeasonID          *int64
	Name              string
	StartsAt          *string
	RegistrationUntil *string
	RegistrationOpen  bool
	Public            bool
	RoundsTotal       int
	RoundMinutes      int
	Info              *string
}

type Tournament struct {
	ID   int64
	Slug string
	TournamentSettings
	SeasonName *string
	// The season whose ELO the individual Bo3s count toward, apart from
	// SeasonID, the season whose qualifier relegation the tournament decides.
	RatingSeasonID   *int64
	RatingSeasonName *string
	Format           string
	Status           string
	CurrentRound     int
	CreatedAt        string
	FinishedAt       *string
	Participants     int
	Pending          int
}

// RegistrationOpenAt says whether teams can register at now.
func (t Tournament) RegistrationOpenAt(now time.Time) bool {
	if !t.RegistrationOpen || t.Status != "setup" {
		return false
	}
	if t.RegistrationUntil == nil {
		return true
	}
	until, err := time.Parse(time.RFC3339, *t.RegistrationUntil)
	return err == nil && now.Before(until)
}

const tournamentQuery = `
	SELECT t.id, t.slug, t.season_id, s.name, t.name, t.starts_at, t.registration_until, t.registration_open,
	       t.public, t.rounds_total, t.round_minutes, t.info, t.status, t.created_at, t.finished_at,
	       coalesce((SELECT max(no) FROM rounds WHERE tournament_id = t.id), 0),
	       (SELECT count(*) FROM participants WHERE tournament_id = t.id),
	       (SELECT count(*) FROM quali_registrations WHERE tournament_id = t.id AND status = 'pending'),
	       t.rating_season_id, rs.name, coalesce(t.competition_format, 'legacy')
	FROM tournaments t LEFT JOIN seasons s ON s.id = t.season_id LEFT JOIN seasons rs ON rs.id = t.rating_season_id`

func scanTournament(row interface{ Scan(...any) error }) (Tournament, error) {
	var t Tournament
	err := row.Scan(&t.ID, &t.Slug, &t.SeasonID, &t.SeasonName, &t.Name, &t.StartsAt, &t.RegistrationUntil,
		&t.RegistrationOpen, &t.Public, &t.RoundsTotal, &t.RoundMinutes, &t.Info, &t.Status, &t.CreatedAt,
		&t.FinishedAt, &t.CurrentRound, &t.Participants, &t.Pending, &t.RatingSeasonID, &t.RatingSeasonName, &t.Format)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoTournament
	}
	return t, err
}

func tournament(ctx context.Context, q querier, id int64) (Tournament, error) {
	return scanTournament(q.QueryRowContext(ctx, tournamentQuery+" WHERE t.id = ?", id))
}

func (s *Store) Tournament(ctx context.Context, id int64) (Tournament, error) {
	return tournament(ctx, s.db, id)
}

func (s *Store) Tournaments(ctx context.Context) ([]Tournament, error) {
	rows, err := s.db.QueryContext(ctx, tournamentQuery+" ORDER BY t.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tournament{}
	for rows.Next() {
		t, err := scanTournament(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CurrentTournament is the public one the qualifier pages show: a running
// one, else the newest one still to come, else the newest finished one.
func (s *Store) CurrentTournament(ctx context.Context) (*Tournament, error) {
	t, err := scanTournament(s.db.QueryRowContext(ctx, tournamentQuery+`
		WHERE t.public
		ORDER BY CASE t.status WHEN 'running' THEN 0 WHEN 'setup' THEN 1 ELSE 2 END, t.id DESC
		LIMIT 1`))
	if errors.Is(err, ErrNoTournament) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func auditTournament(t TournamentSettings) map[string]any {
	season := "–"
	if t.SeasonID != nil {
		season = strconv.FormatInt(*t.SeasonID, 10)
	}
	info := 0
	if t.Info != nil {
		info = len(*t.Info)
	}
	return map[string]any{
		"season": season, "name": t.Name, "startsAt": text(t.StartsAt), "registrationUntil": text(t.RegistrationUntil),
		"registrationOpen": t.RegistrationOpen, "public": t.Public, "rounds": t.RoundsTotal, "roundMinutes": t.RoundMinutes,
		"infoLength": info,
	}
}

func checkTournamentSeason(ctx context.Context, tx *sql.Tx, t TournamentSettings) error {
	if t.SeasonID == nil {
		return nil
	}
	_, err := seasonName(ctx, tx, *t.SeasonID)
	return err
}

func freeTournamentSlug(ctx context.Context, tx *sql.Tx, name string) (string, error) {
	base := slugFold(name)
	if len(base) > 56 {
		base = base[:56]
	}
	if base == "" {
		base = "turnier"
	}
	slug := base
	for n := 2; ; n++ {
		var taken bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tournaments WHERE slug = ?)", slug).Scan(&taken); err != nil || !taken {
			return slug, err
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}

func (s *Store) CreateTournament(ctx context.Context, t TournamentSettings, by *int64, now time.Time) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := checkTournamentSeason(ctx, tx, t); err != nil {
			return err
		}
		slug, err := freeTournamentSlug(ctx, tx, t.Name)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO tournaments (season_id, slug, name, starts_at, registration_until,
			registration_open, public, rounds_total, round_minutes, info, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			t.SeasonID, slug, t.Name, t.StartsAt, t.RegistrationUntil, t.RegistrationOpen, t.Public, t.RoundsTotal,
			t.RoundMinutes, t.Info, stamp(now)).Scan(&id)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "tournament.create", t.Name, auditTournament(t))
	})
	return id, err
}

func (s *Store) UpdateTournament(ctx context.Context, id int64, t TournamentSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := tournament(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.RoundsTotal < old.CurrentRound {
			return ErrRoundsBelowPlayed
		}
		if err := checkTournamentSeason(ctx, tx, t); err != nil {
			return err
		}
		diff := changed(auditTournament(old.TournamentSettings), auditTournament(t))
		if len(diff["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tournaments SET season_id = ?, name = ?, starts_at = ?,
			registration_until = ?, registration_open = ?, public = ?, rounds_total = ?, round_minutes = ?, info = ?
			WHERE id = ?`, t.SeasonID, t.Name, t.StartsAt, t.RegistrationUntil, t.RegistrationOpen, t.Public,
			t.RoundsTotal, t.RoundMinutes, t.Info, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "tournament.update", t.Name, diff)
	})
}

// DeleteTournament removes a tournament that hasn't started, with its
// participants, registrations and the players created for it that nothing
// else names; teams it created stay.
func (s *Store) DeleteTournament(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		t, err := tournament(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.CurrentRound > 0 {
			return ErrTournamentStarted
		}
		created, err := tournamentNewPlayers(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM tournaments WHERE id = ?", id); err != nil {
			return err
		}
		if err := audit(ctx, tx, by, "tournament.delete", t.Name, nil); err != nil {
			return err
		}
		for _, player := range created {
			if err := deleteUnusedPlayer(ctx, tx, player, by); err != nil {
				return err
			}
		}
		return nil
	})
}

type TParticipant struct {
	ID           int64
	Team         MatchTeam
	LogoPath     *string
	Seed         int
	CheckedInAt  *string
	DroppedAt    *string
	DroppedAfter *int
	Players      int
	Decks        int
}

// TReport is what one side reported, in the pairing's A/B order.
type TReport struct {
	GamesA          int    `json:"gamesA"`
	GamesB          int    `json:"gamesB"`
	IntentionalDraw bool   `json:"intentionalDraw"`
	By              *int64 `json:"by"`
	At              string `json:"at"`
}

func (r TReport) same(o TReport) bool {
	return r.GamesA == o.GamesA && r.GamesB == o.GamesB && r.IntentionalDraw == o.IntentionalDraw
}

type TPairing struct {
	ID              int64
	Round           int
	Table           *int
	A               int64
	B               *int64
	GamesA, GamesB  *int
	IntentionalDraw bool
	Status          string
	ReportA         *TReport
	ReportB         *TReport
	ConfirmedAt     *string
}

func (p TPairing) Bye() bool { return p.B == nil }

type TRound struct {
	No          int
	StartedAt   string
	TimerEndsAt *string
	Pairings    []TPairing
}

// Complete says whether every result of the round is confirmed.
func (r TRound) Complete() bool {
	return !slices.ContainsFunc(r.Pairings, func(p TPairing) bool { return p.Status != "confirmed" })
}

type TournamentState struct {
	Tournament
	Participants []TParticipant
	Rounds       []TRound
	Standings    []swiss.Standing
}

func (st *TournamentState) Participant(id int64) *TParticipant {
	for i := range st.Participants {
		if st.Participants[i].ID == id {
			return &st.Participants[i]
		}
	}
	return nil
}

func (st *TournamentState) ParticipantOfTeam(teamID int64) *TParticipant {
	for i := range st.Participants {
		if st.Participants[i].Team.ID == teamID {
			return &st.Participants[i]
		}
	}
	return nil
}

func (s *Store) TournamentState(ctx context.Context, id int64) (*TournamentState, error) {
	return tournamentState(ctx, s.db, id)
}

func tournamentState(ctx context.Context, q querier, id int64) (*TournamentState, error) {
	t, err := tournament(ctx, q, id)
	if err != nil {
		return nil, err
	}
	st := &TournamentState{Tournament: t, Participants: []TParticipant{}, Rounds: []TRound{}}
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, tm.id, tm.slug, tm.name, tm.logo_path, p.seed, p.checked_in_at, p.dropped_at, p.dropped_after,
		       (SELECT count(*) FROM t_roster r JOIN players pl ON pl.id = r.player_id
		        WHERE r.participant_id = p.id AND pl.erased_at IS NULL),
		       (SELECT count(*) FROM t_decks WHERE participant_id = p.id)
		FROM participants p JOIN teams tm ON tm.id = p.team_id
		WHERE p.tournament_id = ? ORDER BY p.seed, p.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p TParticipant
		if err := rows.Scan(&p.ID, &p.Team.ID, &p.Team.Slug, &p.Team.Name, &p.LogoPath, &p.Seed, &p.CheckedInAt,
			&p.DroppedAt, &p.DroppedAfter, &p.Players, &p.Decks); err != nil {
			return nil, err
		}
		st.Participants = append(st.Participants, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rounds, err := q.QueryContext(ctx, "SELECT no, started_at, timer_ends_at FROM rounds WHERE tournament_id = ? ORDER BY no", id)
	if err != nil {
		return nil, err
	}
	defer rounds.Close()
	for rounds.Next() {
		r := TRound{Pairings: []TPairing{}}
		if err := rounds.Scan(&r.No, &r.StartedAt, &r.TimerEndsAt); err != nil {
			return nil, err
		}
		st.Rounds = append(st.Rounds, r)
	}
	if err := rounds.Err(); err != nil {
		return nil, err
	}
	pairings, err := q.QueryContext(ctx, `
		SELECT id, round_no, table_no, a_participant, b_participant, games_a, games_b, intentional_draw, status,
		       report_a, report_b, confirmed_at
		FROM t_pairings WHERE tournament_id = ? ORDER BY round_no, table_no IS NULL, table_no, id`, id)
	if err != nil {
		return nil, err
	}
	defer pairings.Close()
	for pairings.Next() {
		p, err := scanPairing(pairings)
		if err != nil {
			return nil, err
		}
		if i := p.Round - 1; i >= 0 && i < len(st.Rounds) {
			st.Rounds[i].Pairings = append(st.Rounds[i].Pairings, p)
		}
	}
	if err := pairings.Err(); err != nil {
		return nil, err
	}
	st.Standings = swiss.Standings(st.swissTeams(), st.swissMatches())
	return st, nil
}

func scanPairing(row interface{ Scan(...any) error }) (TPairing, error) {
	var p TPairing
	var a, b sql.NullString
	if err := row.Scan(&p.ID, &p.Round, &p.Table, &p.A, &p.B, &p.GamesA, &p.GamesB, &p.IntentionalDraw, &p.Status,
		&a, &b, &p.ConfirmedAt); err != nil {
		return p, err
	}
	var err error
	if p.ReportA, err = parseReport(a); err != nil {
		return p, err
	}
	p.ReportB, err = parseReport(b)
	return p, err
}

func parseReport(s sql.NullString) (*TReport, error) {
	if !s.Valid {
		return nil, nil
	}
	var r TReport
	if err := json.Unmarshal([]byte(s.String), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (st *TournamentState) swissTeams() []swiss.Team {
	out := make([]swiss.Team, len(st.Participants))
	for i, p := range st.Participants {
		out[i] = swiss.Team{ID: p.ID, Seed: p.Seed, Dropped: p.DroppedAt != nil}
	}
	return out
}

func (st *TournamentState) swissMatches() []swiss.Match {
	var out []swiss.Match
	for _, r := range st.Rounds {
		for _, p := range r.Pairings {
			m := swiss.Match{Round: r.No, A: p.A, Done: p.Status == "confirmed"}
			if p.B != nil {
				m.B = *p.B
			}
			if p.GamesA != nil && p.GamesB != nil {
				m.GamesA, m.GamesB = *p.GamesA, *p.GamesB
			}
			out = append(out, m)
		}
	}
	return out
}

func (st *TournamentState) current() *TRound {
	if len(st.Rounds) == 0 {
		return nil
	}
	return &st.Rounds[len(st.Rounds)-1]
}

func (st *TournamentState) teamName(participant int64) string {
	if p := st.Participant(participant); p != nil {
		return p.Team.Name
	}
	return ""
}

func roundTarget(st *TournamentState, no int) string {
	return st.Name + ", Runde " + strconv.Itoa(no)
}

// StartRound pairs the next round. Round 1 pairs only the teams that checked
// in and drops the others.
func (s *Store) StartRound(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := tournamentState(ctx, tx, id)
		if err != nil {
			return err
		}
		if st.Status == "complete" {
			return ErrTournamentNotRunning
		}
		if cur := st.current(); cur != nil && !cur.Complete() {
			return ErrRoundOpen
		}
		no := st.CurrentRound + 1
		if no > st.RoundsTotal {
			return ErrAllRoundsPlayed
		}
		if no == 1 {
			var present int
			for _, p := range st.Participants {
				if p.CheckedInAt != nil && p.DroppedAt == nil {
					present++
				}
			}
			if present < 2 {
				return ErrTooFewEntrants
			}
			for i, p := range st.Participants {
				if p.CheckedInAt != nil || p.DroppedAt != nil {
					continue
				}
				if _, err := tx.ExecContext(ctx, "UPDATE participants SET dropped_at = ?, dropped_after = 0 WHERE id = ?", stamp(now), p.ID); err != nil {
					return err
				}
				dropped := stamp(now)
				st.Participants[i].DroppedAt = &dropped
				if err := audit(ctx, tx, by, "tournament.drop", st.Name, map[string]any{"team": p.Team.Name, "absent": true}); err != nil {
					return err
				}
			}
		}
		active := 0
		for _, p := range st.Participants {
			if p.DroppedAt == nil {
				active++
			}
		}
		if active < 2 {
			return ErrTooFewEntrants
		}
		pairs, err := swiss.Pair(st.swissTeams(), st.swissMatches())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO rounds (tournament_id, no, started_at) VALUES (?, ?, ?)", id, no, stamp(now)); err != nil {
			return err
		}
		if err := insertPairings(ctx, tx, id, no, pairs, now, by); err != nil {
			return err
		}
		if no == 1 {
			if _, err := tx.ExecContext(ctx, "UPDATE tournaments SET status = 'running' WHERE id = ?", id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, by, "tournament.round_start", roundTarget(st, no), map[string]any{"pairings": len(pairs)})
	})
}

func insertPairings(ctx context.Context, tx *sql.Tx, id int64, round int, pairs []swiss.Pairing, now time.Time, by *int64) error {
	table := 0
	for _, p := range pairs {
		var err error
		if p.B == 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO t_pairings (tournament_id, round_no, a_participant, games_a, games_b,
				status, confirmed_at, confirmed_by) VALUES (?, ?, ?, ?, 0, 'confirmed', ?, ?)`,
				id, round, p.A, GamesPerMatch, stamp(now), by)
		} else {
			table++
			_, err = tx.ExecContext(ctx, `INSERT INTO t_pairings (tournament_id, round_no, table_no, a_participant, b_participant)
				VALUES (?, ?, ?, ?, ?)`, id, round, table, p.A, p.B)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// ReplacePairings sets the current round's pairings by hand (B 0: a bye), as
// long as none of its matches has a report or a result. Every active team
// must be in exactly one pairing.
func (s *Store) ReplacePairings(ctx context.Context, id int64, pairs []swiss.Pairing, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := tournamentState(ctx, tx, id)
		if err != nil {
			return err
		}
		cur := st.current()
		if cur == nil || st.Status != "running" {
			return ErrTournamentNotRunning
		}
		for _, p := range cur.Pairings {
			if !p.Bye() && (p.Status != "pending" || p.ReportA != nil || p.ReportB != nil) {
				return ErrPairingsPlayed
			}
		}
		seen := map[int64]bool{}
		for _, p := range pairs {
			for _, team := range []int64{p.A, p.B} {
				if team == 0 {
					continue
				}
				part := st.Participant(team)
				if part == nil || part.DroppedAt != nil || seen[team] {
					return ErrBadPairings
				}
				seen[team] = true
			}
			if p.A == 0 || p.A == p.B {
				return ErrBadPairings
			}
		}
		for _, p := range st.Participants {
			if p.DroppedAt == nil && !seen[p.ID] {
				return ErrBadPairings
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM t_pairings WHERE tournament_id = ? AND round_no = ?", id, cur.No); err != nil {
			return err
		}
		ordered := slices.Clone(pairs)
		slices.SortStableFunc(ordered, func(a, b swiss.Pairing) int {
			return boolCmp(a.B == 0, b.B == 0)
		})
		if err := insertPairings(ctx, tx, id, cur.No, ordered, now, by); err != nil {
			return err
		}
		names := make([]string, len(ordered))
		for i, p := range ordered {
			names[i] = st.teamName(p.A) + " – " + st.teamName(p.B)
			if p.B == 0 {
				names[i] = st.teamName(p.A) + " (Freilos)"
			}
		}
		return audit(ctx, tx, by, "tournament.pairings", roundTarget(st, cur.No), map[string]any{"pairings": names})
	})
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// SetRoundTimer starts the current round's timer to end at endsAt, or stops it (nil).
func (s *Store) SetRoundTimer(ctx context.Context, id int64, endsAt *time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := tournamentState(ctx, tx, id)
		if err != nil {
			return err
		}
		cur := st.current()
		if cur == nil || st.Status != "running" {
			return ErrTournamentNotRunning
		}
		var at *string
		if endsAt != nil {
			v := stamp(*endsAt)
			at = &v
		}
		if _, err := tx.ExecContext(ctx, "UPDATE rounds SET timer_ends_at = ? WHERE tournament_id = ? AND no = ?", at, id, cur.No); err != nil {
			return err
		}
		return audit(ctx, tx, by, "tournament.timer", roundTarget(st, cur.No), map[string]any{"endsAt": text(at)})
	})
}

// SetDropped drops a team from the next rounds, or takes it back. A dropped
// team keeps its results and its place in the standings.
func (s *Store) SetDropped(ctx context.Context, participantID int64, dropped bool, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, p, err := participantState(ctx, tx, participantID)
		if err != nil {
			return err
		}
		if st.Status == "complete" {
			return ErrTournamentNotRunning
		}
		if (p.DroppedAt != nil) == dropped {
			return nil
		}
		if dropped {
			_, err = tx.ExecContext(ctx, "UPDATE participants SET dropped_at = ?, dropped_after = ? WHERE id = ?",
				stamp(now), st.CurrentRound, participantID)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE participants SET dropped_at = NULL, dropped_after = NULL WHERE id = ?", participantID)
		}
		if err != nil {
			return err
		}
		action := "tournament.drop"
		if !dropped {
			action = "tournament.undrop"
		}
		return audit(ctx, tx, by, action, st.Name, map[string]any{"team": p.Team.Name})
	})
}

func participantTournament(ctx context.Context, q querier, participantID int64) (int64, error) {
	var tid int64
	err := q.QueryRowContext(ctx, "SELECT tournament_id FROM participants WHERE id = ?", participantID).Scan(&tid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoParticipant
	}
	return tid, err
}

func (s *Store) ParticipantTournament(ctx context.Context, participantID int64) (int64, error) {
	return participantTournament(ctx, s.db, participantID)
}

func participantState(ctx context.Context, q querier, participantID int64) (*TournamentState, *TParticipant, error) {
	tid, err := participantTournament(ctx, q, participantID)
	if err != nil {
		return nil, nil, err
	}
	st, err := tournamentState(ctx, q, tid)
	if err != nil {
		return nil, nil, err
	}
	return st, st.Participant(participantID), nil
}

// SetCheckedIn checks a team in before round 1, or takes it back.
func (s *Store) SetCheckedIn(ctx context.Context, participantID int64, in bool, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, p, err := participantState(ctx, tx, participantID)
		if err != nil {
			return err
		}
		if st.CurrentRound > 0 {
			return ErrTournamentStarted
		}
		if (p.CheckedInAt != nil) == in {
			return nil
		}
		var at *string
		action := "tournament.checkout"
		if in {
			v := stamp(now)
			at, action = &v, "tournament.checkin"
		}
		if _, err := tx.ExecContext(ctx, "UPDATE participants SET checked_in_at = ? WHERE id = ?", at, participantID); err != nil {
			return err
		}
		return audit(ctx, tx, by, action, st.Name, map[string]any{"team": p.Team.Name})
	})
}

func checkResult(r TReport) error {
	if r.GamesA < 0 || r.GamesB < 0 || r.GamesA+r.GamesB > GamesPerMatch {
		return ErrBadResult
	}
	if r.IntentionalDraw != (r.GamesA == 0 && r.GamesB == 0) {
		return ErrBadResult
	}
	return nil
}

func pairingState(ctx context.Context, q querier, pairingID int64) (*TournamentState, *TPairing, error) {
	var tid int64
	err := q.QueryRowContext(ctx, "SELECT tournament_id FROM t_pairings WHERE id = ?", pairingID).Scan(&tid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNoPairing
	}
	if err != nil {
		return nil, nil, err
	}
	st, err := tournamentState(ctx, q, tid)
	if err != nil {
		return nil, nil, err
	}
	for i := range st.Rounds {
		for j := range st.Rounds[i].Pairings {
			if st.Rounds[i].Pairings[j].ID == pairingID {
				return st, &st.Rounds[i].Pairings[j], nil
			}
		}
	}
	return nil, nil, ErrNoPairing
}

func (s *Store) PairingState(ctx context.Context, pairingID int64) (*TournamentState, *TPairing, error) {
	return pairingState(ctx, s.db, pairingID)
}

func pairingTarget(st *TournamentState, p *TPairing) string {
	return roundTarget(st, p.Round) + ": " + st.teamName(p.A) + " – " + st.teamName(*p.B)
}

// ReportResult records one side's report of a current-round match: side A
// or B reports gamesA:gamesB in the pairing's order. It confirms the result
// when the other side reported the same, and is a conflict when not.
func (s *Store) ReportResult(ctx context.Context, pairingID int64, sideA bool, r TReport, by *int64, now time.Time) (string, error) {
	if err := checkResult(r); err != nil {
		return "", err
	}
	var status string
	err := s.Write(ctx, func(tx *sql.Tx) error {
		st, p, err := pairingState(ctx, tx, pairingID)
		if err != nil {
			return err
		}
		if st.Status != "running" {
			return ErrTournamentNotRunning
		}
		if p.Round != st.CurrentRound || p.Bye() {
			return ErrNotCurrentRound
		}
		if p.Status == "confirmed" {
			return ErrPairingConfirmed
		}
		r.By, r.At = by, stamp(now)
		mine, theirs, column := &p.ReportA, p.ReportB, "report_a"
		if !sideA {
			mine, theirs, column = &p.ReportB, p.ReportA, "report_b"
		}
		*mine = &r
		body, err := json.Marshal(r)
		if err != nil {
			return err
		}
		status = "reported"
		switch {
		case theirs == nil:
		case theirs.same(r):
			status = "confirmed"
		default:
			status = "conflict"
		}
		if status == "confirmed" {
			_, err = tx.ExecContext(ctx, `UPDATE t_pairings SET `+column+` = ?, status = 'confirmed', games_a = ?, games_b = ?,
				intentional_draw = ?, confirmed_at = ?, confirmed_by = NULL WHERE id = ?`,
				string(body), r.GamesA, r.GamesB, r.IntentionalDraw, stamp(now), pairingID)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE t_pairings SET "+column+" = ?, status = ? WHERE id = ?", string(body), status, pairingID)
		}
		if err != nil {
			return err
		}
		side := "a"
		if !sideA {
			side = "b"
		}
		return audit(ctx, tx, by, "tournament.report", pairingTarget(st, p), map[string]any{
			"side": side, "result": strconv.Itoa(r.GamesA) + ":" + strconv.Itoa(r.GamesB), "intentionalDraw": r.IntentionalDraw,
			"status": status,
		})
	})
	return status, err
}

// SetResult is an admin's result for any match of the tournament: it confirms
// it, resolving a conflict, or clears it (nil) back to the reports.
func (s *Store) SetResult(ctx context.Context, pairingID int64, r *TReport, by *int64, now time.Time) error {
	if r != nil {
		if err := checkResult(*r); err != nil {
			return err
		}
	}
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, p, err := pairingState(ctx, tx, pairingID)
		if err != nil {
			return err
		}
		if p.Bye() {
			return ErrNoPairing
		}
		if st.Status == "complete" {
			return ErrTournamentNotRunning
		}
		target := pairingTarget(st, p)
		if r == nil {
			status := "pending"
			switch {
			case p.ReportA != nil && p.ReportB != nil:
				status = "conflict"
				if p.ReportA.same(*p.ReportB) {
					status = "reported"
				}
			case p.ReportA != nil || p.ReportB != nil:
				status = "reported"
			}
			if _, err := tx.ExecContext(ctx, `UPDATE t_pairings SET status = ?, games_a = NULL, games_b = NULL,
				intentional_draw = 0, confirmed_at = NULL, confirmed_by = NULL WHERE id = ?`, status, pairingID); err != nil {
				return err
			}
			return audit(ctx, tx, by, "tournament.result_clear", target, nil)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE t_pairings SET status = 'confirmed', games_a = ?, games_b = ?,
			intentional_draw = ?, confirmed_at = ?, confirmed_by = ? WHERE id = ?`,
			r.GamesA, r.GamesB, r.IntentionalDraw, stamp(now), by, pairingID); err != nil {
			return err
		}
		detail := map[string]any{"result": strconv.Itoa(r.GamesA) + ":" + strconv.Itoa(r.GamesB), "intentionalDraw": r.IntentionalDraw}
		if p.Status == "conflict" {
			detail["conflict"] = true
		}
		return audit(ctx, tx, by, "tournament.result", target, detail)
	})
}

// FinishTournament ends the tournament once every result is in. Its decks go
// public, and the registrations' personal data is deleted.
func (s *Store) FinishTournament(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := tournamentState(ctx, tx, id)
		if err != nil {
			return err
		}
		if st.Status != "running" {
			return ErrTournamentNotRunning
		}
		if cur := st.current(); cur != nil && !cur.Complete() {
			return ErrRoundOpen
		}
		if _, err := tx.ExecContext(ctx, "UPDATE tournaments SET status = 'complete', finished_at = ? WHERE id = ?", stamp(now), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE rounds SET timer_ends_at = NULL WHERE tournament_id = ?", id); err != nil {
			return err
		}
		if err := purgeRegistrations(ctx, tx, "tournament_id = ?", id); err != nil {
			return err
		}
		detail := map[string]any{"rounds": st.CurrentRound}
		if len(st.Standings) > 0 {
			detail["winner"] = st.teamName(st.Standings[0].ID)
		}
		return audit(ctx, tx, by, "tournament.finish", st.Name, detail)
	})
}

// ActiveParticipation is the team's place in a tournament that hasn't
// finished, if it has one: a running tournament before one still in setup,
// so a team entered in the next one can still report in the current one.
func (s *Store) ActiveParticipation(ctx context.Context, teamID int64) (*TournamentState, *TParticipant, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `SELECT p.id FROM participants p JOIN tournaments t ON t.id = p.tournament_id
		WHERE p.team_id = ? AND t.status <> 'complete'
		ORDER BY t.status = 'running' DESC, t.id DESC LIMIT 1`, teamID).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return participantState(ctx, s.db, pid)
}

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"inkwell/internal/league"
)

// The championship of a dach2027 season (Ligakonzept 2027 §6, season-4.md §5):
// Liga 1 only. Seeding freezes Liga 1's complete, unambiguous table once the
// makeup week is over and pairs #1 v #4 and #2 v #3 for the finals weekend's
// first day; the final pairs the semis' confirmed winners on its second day.
// The legacy playoffs (SeedPlayoffs, AdvancePlayoffs) refuse dach2027 seasons.

var (
	ErrNotDachSeason            = errors.New("the season is not played under dach2027")
	ErrDachChampionshipOnly     = errors.New("a dach2027 season's postseason is its championship")
	ErrChampionshipSeeded       = errors.New("the championship is seeded already")
	ErrChampionshipUnseeded     = errors.New("the championship isn't seeded")
	ErrChampionshipManual       = errors.New("the season has championship matches the championship didn't create")
	ErrChampionshipMakeups      = errors.New("the makeup week isn't over")
	ErrChampionshipNoFinals     = errors.New("the season has no two-day finals weekend")
	ErrChampionshipHeld         = errors.New("a Liga 1 duel is held for a league decision")
	ErrChampionshipIncomplete   = errors.New("Liga 1's regular season is incomplete")
	ErrChampionshipAmbiguous    = errors.New("Liga 1's table doesn't decide the seeds")
	ErrChampionshipStale        = errors.New("the bracket changed since it was shown")
	ErrChampionshipSeeding      = errors.New("Liga 1's table no longer gives the semis' pairings")
	ErrChampionshipUndecided    = errors.New("a semi's result doesn't name a winner")
	ErrChampionshipAdvanced     = errors.New("the final exists already")
	ErrChampionshipLinked       = errors.New("a semi is withdrawn only with the whole bracket")
	ErrChampionshipDay          = errors.New("a championship match is played on its fixed day")
	ErrChampionshipNotLiga1Team = errors.New("a seeded team isn't in Liga 1")
)

// Why the championship can't be seeded yet.
const (
	SeedBlockSeeded     = "seeded"
	SeedBlockManual     = "manual"
	SeedBlockNoFinals   = "no_finals"
	SeedBlockMakeups    = "makeups"
	SeedBlockHeld       = "held"
	SeedBlockIncomplete = "incomplete"
	SeedBlockAmbiguous  = "ambiguous"
)

// Why the final can't be drawn yet.
const (
	AdvanceBlockUnseeded  = "unseeded"
	AdvanceBlockAdvanced  = "advanced"
	AdvanceBlockOpen      = "open"
	AdvanceBlockUndecided = "undecided"
	AdvanceBlockSeeding   = "seeding"
)

// DachKnockout is a championship match with its current confirmed result.
type DachKnockout struct {
	KnockoutAdmin
	// 0 while there is no current result (never published, or reopened).
	Revision  int
	DecidedBy DachDecision
	// "a", "b", or "" without a winner.
	DuelWinner string
	// Room events and result revisions, which keep the match from being deleted.
	RoomEvents int
	Results    int
}

func (k DachKnockout) played() bool { return k.RoomEvents > 0 || k.Results > 0 || k.IsLive }

func (k DachKnockout) winnerTeam() league.Team {
	if k.DuelWinner == "a" {
		return k.TeamA
	}
	return k.TeamB
}

// decided says the current result names a winner the bracket may advance:
// regulation, a no-show or the captains' Bo1 the result needed.
func (k DachKnockout) decided() bool {
	switch k.DecidedBy {
	case DachByTables, DachByGames, DachByNoShow, DachByCaptain:
		return k.Revision > 0 && (k.DuelWinner == "a" || k.DuelWinner == "b")
	}
	return false
}

type DachChampionshipAdmin struct {
	Seeded   bool
	FrozenAt string
	// Europe/Berlin dates: from the bracket once seeded, else from the season's
	// finals weekend ("" without one).
	SemisOn, FinalOn string
	// The makeup week's last day, "" without one.
	MakeupsEnd string
	// Liga 1 as frozen once seeded, else as it stands.
	Division1 []league.DuelRow
	// Liga 1 duels held for a league decision, and regular Liga 1 matches
	// without a current result.
	Held, Open int
	// The semis the table gives now; nil while it gives none.
	Proposal  *[2]league.Pairing
	SeedBlock string
	Semi1     *DachKnockout
	Semi2     *DachKnockout
	Final     *DachKnockout
	// The table as it stands no longer gives the semis' pairings: a late
	// regular-season correction, for the league to rule on.
	SeedingChanged bool
	// A semi's current winner is no longer in the final.
	FinalStale   bool
	AdvanceBlock string
	Champion     *league.Team
}

type frozenDuelRow struct {
	Rank        int   `json:"rank"`
	TeamID      int64 `json:"teamId"`
	Points      int   `json:"points"`
	Played      int   `json:"played"`
	Wins        int   `json:"wins"`
	Draws       int   `json:"draws"`
	Losses      int   `json:"losses"`
	TableWins   int   `json:"tableWins"`
	TableDraws  int   `json:"tableDraws"`
	TableLosses int   `json:"tableLosses"`
	GameWins    int   `json:"gameWins"`
	GameLosses  int   `json:"gameLosses"`
	NoShows     int   `json:"noShows"`
	Deduction   int   `json:"pointDeduction"`
	Unresolved  bool  `json:"unresolved"`
}

type championshipRow struct {
	standings          string
	semi1, semi2       int64
	semisOn, finalOn   string
	frozenAt           string
	final              sql.NullInt64
	semi1Rev, semi2Rev sql.NullInt64
}

func loadChampionship(ctx context.Context, q querier, seasonID int64) (*championshipRow, error) {
	var c championshipRow
	err := q.QueryRowContext(ctx, `SELECT standings, semi1_id, semi2_id, semis_on, final_on, frozen_at, final_id,
			semi1_revision, semi2_revision
		FROM dach_championships WHERE season_id = ?`, seasonID).
		Scan(&c.standings, &c.semi1, &c.semi2, &c.semisOn, &c.finalOn, &c.frozenAt, &c.final, &c.semi1Rev, &c.semi2Rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

func requireDachSeason(ctx context.Context, q querier, seasonID int64) error {
	f, err := seasonCompetitionFormat(ctx, q, seasonID)
	if err != nil {
		return err
	}
	if f != league.FormatDACH2027 {
		return ErrNotDachSeason
	}
	return nil
}

// refuseDachPlayoffs keeps the legacy playoff steps off a dach2027 season.
func refuseDachPlayoffs(ctx context.Context, q querier, seasonID int64) error {
	f, err := seasonCompetitionFormat(ctx, q, seasonID)
	if err != nil {
		return err
	}
	if f == league.FormatDACH2027 {
		return ErrDachChampionshipOnly
	}
	return nil
}

func dachKnockouts(ctx context.Context, q querier, seasonID int64) (map[string]DachKnockout, error) {
	list, err := knockoutsAdmin(ctx, q, "m.season_id = ? AND m.competition_format = 'dach2027' AND m.stage IN ('semi1', 'semi2', 'final')", seasonID)
	if err != nil {
		return nil, err
	}
	out := map[string]DachKnockout{}
	for _, k := range list {
		d := DachKnockout{KnockoutAdmin: k}
		var winner sql.NullString
		var decided sql.NullString
		err := q.QueryRowContext(ctx, `SELECT
				coalesce((SELECT revision FROM dach_results WHERE match_id = ?1 AND superseded_at IS NULL), 0),
				(SELECT decided_by FROM dach_results WHERE match_id = ?1 AND superseded_at IS NULL),
				(SELECT winner FROM dach_results WHERE match_id = ?1 AND superseded_at IS NULL),
				(SELECT count(*) FROM room_events WHERE match_id = ?1),
				(SELECT count(*) FROM dach_results WHERE match_id = ?1)`, k.ID).
			Scan(&d.Revision, &decided, &winner, &d.RoomEvents, &d.Results)
		if err != nil {
			return nil, err
		}
		d.DecidedBy, d.DuelWinner = DachDecision(decided.String), winner.String
		out[k.Stage] = d
	}
	return out, nil
}

// lastMakeupDay is the season's last makeup day, "" without a makeup week.
func lastMakeupDay(ctx context.Context, q querier, seasonID int64) (string, error) {
	var last sql.NullString
	err := q.QueryRowContext(ctx, "SELECT max(date_to) FROM season_events WHERE season_id = ? AND kind = 'makeup'", seasonID).Scan(&last)
	return last.String, err
}

// finalsWeekend is the season's finals weekend: the semis on its first day,
// the final on its second.
func finalsWeekend(ctx context.Context, q querier, seasonID int64) (semis, final string, err error) {
	rows, err := q.QueryContext(ctx, "SELECT date_from, date_to FROM season_events WHERE season_id = ? AND kind = 'finals'", seasonID)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
		if err := rows.Scan(&semis, &final); err != nil {
			return "", "", err
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	from, err1 := time.Parse(time.DateOnly, semis)
	to, err2 := time.Parse(time.DateOnly, final)
	if n != 1 || err1 != nil || err2 != nil || !to.Equal(from.AddDate(0, 0, 1)) {
		return "", "", nil
	}
	return semis, final, nil
}

// openLiga1 counts Liga 1's regular duels without a current result.
func openLiga1(ctx context.Context, q querier, seasonID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `
		SELECT count(*) FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		WHERE m.season_id = ? AND m.stage = 'regular' AND sa.division = 1 AND sb.division = 1
		  AND NOT EXISTS (SELECT 1 FROM dach_results r WHERE r.match_id = m.id AND r.superseded_at IS NULL)`, seasonID).Scan(&n)
	return n, err
}

type liga1Table struct {
	rows     []league.DuelRow
	held     int
	open     int
	proposal *[2]league.Pairing
	seedErr  error
}

// liveLiga1 is Liga 1 as it stands, through s.db: inside Write the immediate
// transaction holds the write lock, so it matches what the transaction sees
// as long as the transaction hasn't written yet.
func (s *Store) liveLiga1(ctx context.Context, q querier, seasonID int64) (liga1Table, error) {
	var out liga1Table
	tables, held, err := s.DachStandings(ctx, seasonID, league.DefaultDACH2027Policy())
	if err != nil {
		return out, err
	}
	for _, t := range tables {
		if t.Division == 1 {
			out.rows = t.Rows
		}
	}
	for _, h := range held {
		if h.Division == 1 {
			out.held++
		}
	}
	if out.open, err = openLiga1(ctx, q, seasonID); err != nil {
		return out, err
	}
	switch {
	case out.held > 0:
		out.seedErr = ErrChampionshipHeld
	case out.open > 0:
		out.seedErr = ErrChampionshipIncomplete
	default:
		p, err := league.SeedFinals(out.rows)
		switch {
		case errors.Is(err, league.ErrIncompleteTable):
			out.seedErr = fmt.Errorf("%w: %w", ErrChampionshipIncomplete, err)
		case errors.Is(err, league.ErrAmbiguousPosition):
			out.seedErr = fmt.Errorf("%w: %w", ErrChampionshipAmbiguous, err)
		case err != nil:
			return out, err
		default:
			out.proposal = &p
		}
	}
	return out, nil
}

func seedBlock(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrChampionshipHeld):
		return SeedBlockHeld
	case errors.Is(err, ErrChampionshipAmbiguous):
		return SeedBlockAmbiguous
	}
	return SeedBlockIncomplete
}

func berlinDay(t time.Time) string { return t.In(scheduleZone).Format(time.DateOnly) }

func samePairings(a [2]league.Pairing, semi1, semi2 DachKnockout) bool {
	return a[0].Home == semi1.TeamA.Slug && a[0].Away == semi1.TeamB.Slug &&
		a[1].Home == semi2.TeamA.Slug && a[1].Away == semi2.TeamB.Slug
}

func (s *Store) thawLiga1(ctx context.Context, q querier, seasonID int64, snapshot string) ([]league.DuelRow, error) {
	var frozen []frozenDuelRow
	if err := json.Unmarshal([]byte(snapshot), &frozen); err != nil {
		return nil, fmt.Errorf("dach_championships.standings of season %d: %w", seasonID, err)
	}
	out := make([]league.DuelRow, 0, len(frozen))
	for _, r := range frozen {
		var t league.Team
		err := q.QueryRowContext(ctx, "SELECT slug, name, logo_path IS NOT NULL FROM teams WHERE id = ?", r.TeamID).Scan(&t.Slug, &t.Name, &t.HasLogo)
		if err != nil {
			return nil, fmt.Errorf("team %d of season %d's frozen Liga 1: %w", r.TeamID, seasonID, err)
		}
		t.Deduction = r.Deduction
		row := league.DuelRow{TableWins: r.TableWins, TableDraws: r.TableDraws, TableLosses: r.TableLosses, NoShows: r.NoShows, Unresolved: r.Unresolved}
		row.Rank, row.Team, row.Points, row.Played = r.Rank, t, r.Points, r.Played
		row.Wins, row.Draws, row.Losses, row.GameWins, row.GameLosses, row.PointDeduction = r.Wins, r.Draws, r.Losses, r.GameWins, r.GameLosses, r.Deduction
		out = append(out, row)
	}
	return out, nil
}

// DachChampionship is a dach2027 season's championship as the admin sees it.
func (s *Store) DachChampionship(ctx context.Context, seasonID int64, now time.Time) (DachChampionshipAdmin, error) {
	return s.dachChampionship(ctx, s.db, seasonID, now)
}

func (s *Store) dachChampionship(ctx context.Context, q querier, seasonID int64, now time.Time) (DachChampionshipAdmin, error) {
	var out DachChampionshipAdmin
	if err := requireDachSeason(ctx, q, seasonID); err != nil {
		return out, err
	}
	c, err := loadChampionship(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	live, err := s.liveLiga1(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	out.Held, out.Open, out.Proposal = live.held, live.open, live.proposal
	if out.MakeupsEnd, err = lastMakeupDay(ctx, q, seasonID); err != nil {
		return out, err
	}
	matches, err := dachKnockouts(ctx, q, seasonID)
	if err != nil {
		return out, err
	}
	pick := func(stage string) *DachKnockout {
		if k, ok := matches[stage]; ok {
			return &k
		}
		return nil
	}
	out.Semi1, out.Semi2, out.Final = pick("semi1"), pick("semi2"), pick("final")

	if c == nil {
		out.Division1 = live.rows
		out.SemisOn, out.FinalOn, err = finalsWeekend(ctx, q, seasonID)
		if err != nil {
			return out, err
		}
		switch {
		case len(matches) > 0:
			out.SeedBlock = SeedBlockManual
		case out.SemisOn == "":
			out.SeedBlock = SeedBlockNoFinals
		case out.MakeupsEnd != "" && berlinDay(now) <= out.MakeupsEnd:
			out.SeedBlock = SeedBlockMakeups
		default:
			out.SeedBlock = seedBlock(live.seedErr)
		}
		out.AdvanceBlock = AdvanceBlockUnseeded
		return out, nil
	}

	out.Seeded, out.FrozenAt, out.SemisOn, out.FinalOn, out.SeedBlock = true, c.frozenAt, c.semisOn, c.finalOn, SeedBlockSeeded
	if out.Division1, err = s.thawLiga1(ctx, q, seasonID, c.standings); err != nil {
		return out, err
	}
	if out.Semi1 == nil || out.Semi2 == nil || out.Semi1.ID != c.semi1 || out.Semi2.ID != c.semi2 {
		return out, fmt.Errorf("season %d: championship semis %d, %d are not the season's", seasonID, c.semi1, c.semi2)
	}
	out.SeedingChanged = live.proposal == nil || !samePairings(*live.proposal, *out.Semi1, *out.Semi2)
	switch {
	case c.final.Valid:
		out.AdvanceBlock = AdvanceBlockAdvanced
		if out.Final == nil || out.Final.ID != c.final.Int64 {
			return out, fmt.Errorf("season %d: championship final %d is not the season's", seasonID, c.final.Int64)
		}
		f := out.Final
		out.FinalStale = !out.Semi1.decided() || !out.Semi2.decided() ||
			f.TeamA.Slug != out.Semi1.winnerTeam().Slug || f.TeamB.Slug != out.Semi2.winnerTeam().Slug
		if !out.FinalStale && f.decided() {
			champ := f.winnerTeam()
			out.Champion = &champ
		}
	case out.Semi1.Revision == 0 || out.Semi2.Revision == 0:
		out.AdvanceBlock = AdvanceBlockOpen
	case !out.Semi1.decided() || !out.Semi2.decided():
		out.AdvanceBlock = AdvanceBlockUndecided
	case out.SeedingChanged:
		out.AdvanceBlock = AdvanceBlockSeeding
	}
	return out, nil
}

func pairingDetail(p league.Pairing, names map[string]string) string {
	return names[p.Home] + " – " + names[p.Away]
}

// SeedDachChampionship freezes Liga 1's table and creates the semis, #1 v #4
// as semi 1 and #2 v #3 as semi 2, the higher seed as team A. want is the
// pairing the admin was shown: a table that changed since is
// ErrChampionshipStale.
func (s *Store) SeedDachChampionship(ctx context.Context, seasonID int64, want [2]league.Pairing, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		ch, err := s.dachChampionship(ctx, tx, seasonID, now)
		if err != nil {
			return err
		}
		switch ch.SeedBlock {
		case "":
		case SeedBlockSeeded:
			return ErrChampionshipSeeded
		case SeedBlockManual:
			return ErrChampionshipManual
		case SeedBlockNoFinals:
			return ErrChampionshipNoFinals
		case SeedBlockMakeups:
			return ErrChampionshipMakeups
		case SeedBlockHeld:
			return ErrChampionshipHeld
		case SeedBlockAmbiguous:
			return ErrChampionshipAmbiguous
		default:
			return ErrChampionshipIncomplete
		}
		if ch.Proposal == nil || *ch.Proposal != want {
			return ErrChampionshipStale
		}
		ids, err := seasonTeamIDs(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		teams := map[string]league.Team{}
		names := map[string]string{}
		frozen := make([]frozenDuelRow, len(ch.Division1))
		for i, r := range ch.Division1 {
			teams[r.Team.Slug], names[r.Team.Slug] = r.Team, r.Team.Name
			frozen[i] = frozenDuelRow{Rank: r.Rank, TeamID: ids[r.Team.Slug], Points: r.Points, Played: r.Played,
				Wins: r.Wins, Draws: r.Draws, Losses: r.Losses, TableWins: r.TableWins, TableDraws: r.TableDraws,
				TableLosses: r.TableLosses, GameWins: r.GameWins, GameLosses: r.GameLosses, NoShows: r.NoShows,
				Deduction: r.PointDeduction, Unresolved: r.Unresolved}
		}
		p := *ch.Proposal
		for _, slug := range []string{p[0].Home, p[0].Away, p[1].Home, p[1].Away} {
			if _, ok := teams[slug]; !ok || ids[slug] == 0 {
				return ErrChampionshipNotLiga1Team
			}
		}
		snapshot, err := json.Marshal(frozen)
		if err != nil {
			return err
		}
		if _, err := insertKnockouts(ctx, tx, seasonID, []newKnockout{
			{"semi1", teams[p[0].Home], teams[p[0].Away]},
			{"semi2", teams[p[1].Home], teams[p[1].Away]},
		}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO dach_championships (season_id, standings, semi1_id, semi2_id, semis_on, final_on,
				frozen_at, frozen_by)
			VALUES (?1, ?2,
				(SELECT id FROM matches WHERE season_id = ?1 AND stage = 'semi1' AND competition_format = 'dach2027'),
				(SELECT id FROM matches WHERE season_id = ?1 AND stage = 'semi2' AND competition_format = 'dach2027'),
				?3, ?4, ?5, ?6)`, seasonID, string(snapshot), ch.SemisOn, ch.FinalOn, stamp(now), by)
		if err != nil {
			return err
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "championship.seed", season+", Liga 1", map[string]any{
			"semi1": pairingDetail(p[0], names), "semi2": pairingDetail(p[1], names), "semisOn": ch.SemisOn,
		})
	})
}

// AdvanceDachChampionship draws the final: semi 1's winner (team A) against
// semi 2's. semi1Rev and semi2Rev are the result revisions the admin was
// shown; a result corrected since is ErrChampionshipStale.
func (s *Store) AdvanceDachChampionship(ctx context.Context, seasonID int64, semi1Rev, semi2Rev int, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		ch, err := s.dachChampionship(ctx, tx, seasonID, now)
		if err != nil {
			return err
		}
		switch ch.AdvanceBlock {
		case "":
		case AdvanceBlockUnseeded:
			return ErrChampionshipUnseeded
		case AdvanceBlockAdvanced:
			return ErrChampionshipAdvanced
		case AdvanceBlockOpen:
			return ErrSemisOpen
		case AdvanceBlockUndecided:
			return ErrChampionshipUndecided
		case AdvanceBlockSeeding:
			return ErrChampionshipSeeding
		default:
			return fmt.Errorf("advance blocked: %s", ch.AdvanceBlock)
		}
		if ch.Semi1.Revision != semi1Rev || ch.Semi2.Revision != semi2Rev {
			return ErrChampionshipStale
		}
		a, b := ch.Semi1.winnerTeam(), ch.Semi2.winnerTeam()
		if _, err := insertKnockouts(ctx, tx, seasonID, []newKnockout{{"final", a, b}}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE dach_championships SET
				final_id = (SELECT id FROM matches WHERE season_id = ?1 AND stage = 'final' AND competition_format = 'dach2027'),
				semi1_revision = ?2, semi2_revision = ?3, advanced_at = ?4, advanced_by = ?5
			WHERE season_id = ?1 AND final_id IS NULL`, seasonID, semi1Rev, semi2Rev, stamp(now), by)
		if err != nil {
			return err
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "championship.advance", season+", Liga 1", map[string]any{
			"final": pairing(a, b), "semi1Revision": semi1Rev, "semi2Revision": semi2Rev, "finalOn": ch.FinalOn,
		})
	})
}

// DiscardDachChampionship withdraws a bracket no one has started playing:
// both semis and the frozen table, so it can be seeded anew after a late
// correction. A drawn final has to go first.
func (s *Store) DiscardDachChampionship(ctx context.Context, seasonID int64, now time.Time, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		ch, err := s.dachChampionship(ctx, tx, seasonID, now)
		if err != nil {
			return err
		}
		if !ch.Seeded {
			return ErrChampionshipUnseeded
		}
		if ch.Final != nil {
			return ErrKnockoutHasNextOne
		}
		if ch.Semi1.played() || ch.Semi2.played() {
			return ErrKnockoutPlayed
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM dach_championships WHERE season_id = ?", seasonID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM matches WHERE id IN (?, ?)", ch.Semi1.ID, ch.Semi2.ID); err != nil {
			return err
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "championship.discard", season+", Liga 1", map[string]any{
			"semi1": pairing(ch.Semi1.TeamA, ch.Semi1.TeamB), "semi2": pairing(ch.Semi2.TeamA, ch.Semi2.TeamB),
		})
	})
}

// championshipMatch is the bracket's stage of match id: "semi1", "semi2",
// "final", or "" for a match outside every dach2027 bracket.
func championshipMatch(ctx context.Context, q querier, id int64) (stage, semisOn, finalOn string, err error) {
	err = q.QueryRowContext(ctx, `SELECT CASE ?1 WHEN semi1_id THEN 'semi1' WHEN semi2_id THEN 'semi2' ELSE 'final' END,
			semis_on, final_on
		FROM dach_championships WHERE ?1 IN (semi1_id, semi2_id, final_id)`, id).Scan(&stage, &semisOn, &finalOn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", nil
	}
	return stage, semisOn, finalOn, err
}

// checkChampionshipDay keeps a bracket match on its fixed day.
func checkChampionshipDay(ctx context.Context, q querier, id int64, at *string) error {
	stage, semisOn, finalOn, err := championshipMatch(ctx, q, id)
	if err != nil || stage == "" || at == nil {
		return err
	}
	t, err := time.Parse(time.RFC3339, *at)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrChampionshipDay, *at)
	}
	day := semisOn
	if stage == "final" {
		day = finalOn
	}
	if berlinDay(t) != day {
		return ErrChampionshipDay
	}
	return nil
}

// deleteChampionshipMatch deletes a bracket's final no one has started
// playing; handled is false for a match outside every bracket, which only a
// started dach2027 duel keeps. Semis go only with the whole bracket
// (DiscardDachChampionship).
func deleteChampionshipMatch(ctx context.Context, tx *sql.Tx, k KnockoutAdmin, seasonID int64, by *int64) (handled bool, err error) {
	stage, _, _, err := championshipMatch(ctx, tx, k.ID)
	if err != nil {
		return false, err
	}
	if stage == "" {
		return false, refuseStartedDuel(ctx, tx, k.ID)
	}
	if stage != "final" {
		return true, ErrChampionshipLinked
	}
	matches, err := dachKnockouts(ctx, tx, seasonID)
	if err != nil {
		return true, err
	}
	if f := matches["final"]; f.played() {
		return true, ErrKnockoutPlayed
	}
	if _, err := tx.ExecContext(ctx, `UPDATE dach_championships SET final_id = NULL, semi1_revision = NULL,
		semi2_revision = NULL, advanced_at = NULL, advanced_by = NULL WHERE season_id = ?`, seasonID); err != nil {
		return true, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM matches WHERE id = ?", k.ID); err != nil {
		return true, err
	}
	season, err := seasonName(ctx, tx, seasonID)
	if err != nil {
		return true, err
	}
	return true, audit(ctx, tx, by, "playoffs.delete", knockoutTarget(season, k), nil)
}

// refuseStartedDuel keeps a dach2027 match whose room or results exist from
// being deleted: its room events would go with it. Result revisions keep any
// match, whatever its format now.
func refuseStartedDuel(ctx context.Context, q querier, id int64) error {
	var started bool
	err := q.QueryRowContext(ctx, `SELECT (competition_format = 'dach2027' AND (is_live
			OR EXISTS (SELECT 1 FROM room_events WHERE match_id = ?1)))
			OR EXISTS (SELECT 1 FROM dach_results WHERE match_id = ?1)
		FROM matches WHERE id = ?1`, id).Scan(&started)
	if err != nil {
		return err
	}
	if started {
		return ErrKnockoutPlayed
	}
	return nil
}

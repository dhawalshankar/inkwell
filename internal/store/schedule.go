package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	_ "time/tzdata"

	"inkwell/internal/league"
)

// The admin's schedule (/admin/spielplan): a season's regular matches with
// their meta (date, stream, judge, …), and a round robin generated from the
// matchdays. Knockout matches are listed but belong to the playoffs page.

var scheduleZone = mustZone("Europe/Berlin")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

type ScheduleTeam struct {
	ID       int64
	Slug     string
	Name     string
	Division int
}

type ScheduleAccount struct {
	ID   int64
	Name string
}

// MatchSettings is what an admin sets on a regular match. ScheduledAt is RFC
// 3339; JudgeID is accounts.id, StreamerID streamers.id (the match's streams row).
type MatchSettings struct {
	MatchdayID   int64
	TeamA, TeamB int64
	ScheduledAt  *string
	StreamURL    *string
	VodURL       *string
	Featured     bool
	BlindMode    bool
	JudgeID      *int64
	StreamerID   *int64
}

type ScheduleMatch struct {
	ID    int64
	Stage string
	// Nil for a knockout match, which has no matchday (MatchdayID 0).
	MatchdayNo *int
	MatchSettings
	A, B      ScheduleTeam
	Published bool
	HasResult bool
	// An official score (score_a) is set.
	Official bool
	IsLive   bool
	InReview bool
	Judge    *ScheduleAccount
	Streamer *ScheduleAccount
	Imported bool
	Games    int
	Decks    int
}

func (m ScheduleMatch) hasAnyResult() bool { return m.HasResult || m.Official || m.Published }

type ScheduleProblem string

const (
	ProblemNoMatch         ScheduleProblem = "no_match"
	ProblemKnockout        ScheduleProblem = "knockout"
	ProblemNoMatchday      ScheduleProblem = "no_matchday"
	ProblemNotEntered      ScheduleProblem = "not_entered"
	ProblemQualifier       ScheduleProblem = "qualifier"
	ProblemSameTeam        ScheduleProblem = "same_team"
	ProblemOtherDivision   ScheduleProblem = "other_division"
	ProblemOutsideMatchday ScheduleProblem = "outside_matchday"
	ProblemPairingTaken    ScheduleProblem = "pairing_taken"
	ProblemTeamBusy        ScheduleProblem = "team_busy"
	ProblemHasGames        ScheduleProblem = "has_games"
	ProblemHasDecks        ScheduleProblem = "has_decks"
	ProblemHasResult       ScheduleProblem = "has_result"
	ProblemLive            ScheduleProblem = "live"
	// The match room has events, or an admin confirmed a duel in it.
	ProblemHasRoom         ScheduleProblem = "has_room"
	ProblemNoJudge         ScheduleProblem = "no_judge"
	ProblemNoStreamer      ScheduleProblem = "no_streamer"
	ProblemTooFewTeams     ScheduleProblem = "too_few_teams"
	ProblemTooFewMatchdays ScheduleProblem = "too_few_matchdays"
	// The format wants Need teams in the division, which has Have.
	ProblemTeamCount ScheduleProblem = "team_count"
	// The previous season's relegation matches have no result yet.
	ProblemRelegationPending ScheduleProblem = "relegation_pending"
	// The division's schedule wouldn't be a complete round robin (RoundRobinCheck).
	ProblemIncompleteRoundRobin ScheduleProblem = "incomplete_round_robin"
)

// ScheduleError says why a schedule change is refused, and which request
// field it is about ("" for none).
type ScheduleError struct {
	Problem ScheduleProblem
	Field   string
	// The team that already plays on the matchday (ProblemTeamBusy).
	Team string
	// Matchdays a round robin needs and the season has (ProblemTooFewMatchdays).
	Need, Have int
}

func (e *ScheduleError) Error() string {
	return fmt.Sprintf("schedule: %s (%s)", e.Problem, e.Field)
}

func problem(p ScheduleProblem, field string) error { return &ScheduleError{Problem: p, Field: field} }

// ScheduleTeams lists a season's entered teams by division, then sort order
// and name; qualifier teams aren't part of a division's schedule.
func (s *Store) ScheduleTeams(ctx context.Context, seasonID int64) ([]ScheduleTeam, error) {
	return scheduleTeams(ctx, s.db, seasonID, 0)
}

// scheduleTeams is the season's teams, only division's unless it is 0.
func scheduleTeams(ctx context.Context, q querier, seasonID int64, division int) ([]ScheduleTeam, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name, st.division FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ?1 AND NOT st.is_qualifier AND (?2 = 0 OR st.division = ?2)
		ORDER BY st.division, t.sort_order, t.name, t.id`, seasonID, division)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleTeam{}
	for rows.Next() {
		var t ScheduleTeam
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name, &t.Division); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ScheduleAccounts lists the accounts with a role that aren't disabled, by
// name, for assigning judges.
func (s *Store) ScheduleAccounts(ctx context.Context, role string) ([]ScheduleAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, coalesce(nullif(a.name, ''), a.email) AS label FROM accounts a
		JOIN account_roles r ON r.account_id = a.id AND r.role = ?
		WHERE a.disabled_at IS NULL ORDER BY label COLLATE NOCASE, a.id`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleAccount{}
	for rows.Next() {
		var a ScheduleAccount
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

const scheduleMatchQuery = `
	SELECT m.id, m.stage, m.matchday_id, md.no, m.team_a, ta.slug, ta.name, sa.division, m.team_b, tb.slug, tb.name, sb.division,
	       m.scheduled_at, m.stream_url, m.vod_url, m.featured, m.blind_mode, m.published, m.has_result, m.score_a IS NOT NULL, m.is_live, m.is_live AND m.in_review,
	       m.judge_id, coalesce(nullif(j.name, ''), j.email, ''), x.streamer_id, coalesce(xs.name, ''),
	       m.source_id IS NOT NULL,
	       (SELECT count(*) FROM games g WHERE g.match_id = m.id),
	       (SELECT count(*) FROM deck_submissions d WHERE d.match_id = m.id),
	       m.season_id
	FROM matches m
	LEFT JOIN matchdays md ON md.id = m.matchday_id
	JOIN teams ta ON ta.id = m.team_a
	JOIN teams tb ON tb.id = m.team_b
	JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
	JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
	LEFT JOIN accounts j ON j.id = m.judge_id
	LEFT JOIN streams x ON x.match_id = m.id
	LEFT JOIN streamers xs ON xs.id = x.streamer_id`

func scanScheduleMatch(row interface{ Scan(...any) error }) (ScheduleMatch, int64, error) {
	var m ScheduleMatch
	var season int64
	var judge, streamer string
	var matchday *int64
	err := row.Scan(&m.ID, &m.Stage, &matchday, &m.MatchdayNo,
		&m.A.ID, &m.A.Slug, &m.A.Name, &m.A.Division, &m.B.ID, &m.B.Slug, &m.B.Name, &m.B.Division,
		&m.ScheduledAt, &m.StreamURL, &m.VodURL, &m.Featured, &m.BlindMode, &m.Published, &m.HasResult, &m.Official, &m.IsLive, &m.InReview,
		&m.JudgeID, &judge, &m.StreamerID, &streamer, &m.Imported, &m.Games, &m.Decks, &season)
	m.TeamA, m.TeamB = m.A.ID, m.B.ID
	if matchday != nil {
		m.MatchdayID = *matchday
	}
	if m.JudgeID != nil {
		m.Judge = &ScheduleAccount{*m.JudgeID, judge}
	}
	if m.StreamerID != nil {
		m.Streamer = &ScheduleAccount{*m.StreamerID, streamer}
	}
	return m, season, err
}

// ScheduleMatches lists all of a season's matches, regular ones by matchday
// and date, then the knockout stages.
func (s *Store) ScheduleMatches(ctx context.Context, seasonID int64) ([]ScheduleMatch, error) {
	rows, err := s.db.QueryContext(ctx, scheduleMatchQuery+`
		WHERE m.season_id = ?
		ORDER BY md.no IS NULL, md.no,
		         CASE m.stage WHEN 'regular' THEN 0 WHEN 'semi1' THEN 1 WHEN 'semi2' THEN 2 WHEN 'third' THEN 3
		                      WHEN 'final' THEN 4 WHEN 'div1_relegation' THEN 5 ELSE 6 END,
		         m.scheduled_at IS NULL, m.scheduled_at, m.id`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleMatch{}
	for rows.Next() {
		m, _, err := scanScheduleMatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func scheduleMatch(ctx context.Context, q querier, id int64) (ScheduleMatch, int64, error) {
	m, season, err := scanScheduleMatch(q.QueryRowContext(ctx, scheduleMatchQuery+" WHERE m.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, 0, problem(ProblemNoMatch, "")
	}
	return m, season, err
}

func (s *Store) ScheduleMatch(ctx context.Context, id int64) (ScheduleMatch, error) {
	m, _, err := scheduleMatch(ctx, s.db, id)
	return m, err
}

// matchFacts is what checkMatch looked up, for the audit entry.
type matchFacts struct {
	matchdayNo   int
	teamA, teamB string
	judge        string
	streamer     string
}

func (f matchFacts) target(season string) string {
	return matchdayTarget(season, f.matchdayNo) + ": " + f.teamA + " – " + f.teamB
}

func factsOf(m ScheduleMatch) matchFacts {
	f := matchFacts{teamA: m.A.Name, teamB: m.B.Name}
	if m.MatchdayNo != nil {
		f.matchdayNo = *m.MatchdayNo
	}
	if m.Judge != nil {
		f.judge = m.Judge.Name
	}
	if m.Streamer != nil {
		f.streamer = m.Streamer.Name
	}
	return f
}

func orDash(p *string) any {
	if p == nil {
		return "–"
	}
	return *p
}

func (f matchFacts) audit(m MatchSettings) map[string]any {
	dash := func(s string) any {
		if s == "" {
			return "–"
		}
		return s
	}
	return map[string]any{
		"matchday": f.matchdayNo, "teamA": f.teamA, "teamB": f.teamB, "scheduledAt": orDash(m.ScheduledAt),
		"streamUrl": orDash(m.StreamURL), "vodUrl": orDash(m.VodURL), "featured": m.Featured, "blindMode": m.BlindMode,
		"judge": dash(f.judge), "streamer": dash(f.streamer),
	}
}

func sameID(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// checkMatch checks a regular match of a season against the matchday, the
// teams entered and the other matches on that matchday; matchID is the match
// itself (0 for a new one), before its settings so far.
func checkMatch(ctx context.Context, tx *sql.Tx, seasonID, matchID int64, m, before MatchSettings) (matchFacts, error) {
	var f matchFacts
	var from, to string
	err := tx.QueryRowContext(ctx, "SELECT no, coalesce(date_from, ''), coalesce(date_to, '') FROM matchdays WHERE id = ? AND season_id = ?",
		m.MatchdayID, seasonID).Scan(&f.matchdayNo, &from, &to)
	if errors.Is(err, sql.ErrNoRows) {
		return f, problem(ProblemNoMatchday, "matchday")
	}
	if err != nil {
		return f, err
	}
	var divisions [2]int
	for i, side := range []struct {
		id    int64
		field string
		name  *string
	}{{m.TeamA, "teamA", &f.teamA}, {m.TeamB, "teamB", &f.teamB}} {
		var division sql.NullInt64
		var qualifier sql.NullBool
		err := tx.QueryRowContext(ctx, `SELECT t.name, st.division, st.is_qualifier FROM teams t
			LEFT JOIN season_teams st ON st.team_id = t.id AND st.season_id = ? WHERE t.id = ?`, seasonID, side.id).
			Scan(side.name, &division, &qualifier)
		switch {
		case errors.Is(err, sql.ErrNoRows) || err == nil && !division.Valid:
			return f, problem(ProblemNotEntered, side.field)
		case err != nil:
			return f, err
		case qualifier.Bool:
			return f, problem(ProblemQualifier, side.field)
		}
		divisions[i] = int(division.Int64)
	}
	switch {
	case m.TeamA == m.TeamB:
		return f, problem(ProblemSameTeam, "teamB")
	case divisions[0] != divisions[1]:
		return f, problem(ProblemOtherDivision, "teamB")
	}
	if m.ScheduledAt != nil && from != "" && to != "" {
		at, err := time.Parse(time.RFC3339, *m.ScheduledAt)
		if err != nil {
			return f, err
		}
		if day := at.In(scheduleZone).Format(time.DateOnly); day < from || day > to {
			makeups, err := seasonMakeups(ctx, tx, seasonID)
			if err != nil {
				return f, err
			}
			inMakeup := false
			for _, w := range makeups {
				inMakeup = inMakeup || day > to && day >= w[0] && day <= w[1]
			}
			if !inMakeup {
				return f, problem(ProblemOutsideMatchday, "scheduledAt")
			}
		}
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM matches WHERE matchday_id = ?1 AND id <> ?2
		AND (team_a = ?3 AND team_b = ?4 OR team_a = ?4 AND team_b = ?3)`, m.MatchdayID, matchID, m.TeamA, m.TeamB).Scan(&n); err != nil {
		return f, err
	}
	if n > 0 {
		return f, problem(ProblemPairingTaken, "teamB")
	}
	for _, side := range []struct {
		id          int64
		field, name string
	}{{m.TeamA, "teamA", f.teamA}, {m.TeamB, "teamB", f.teamB}} {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM matches WHERE matchday_id = ? AND id <> ? AND ? IN (team_a, team_b)",
			m.MatchdayID, matchID, side.id).Scan(&n); err != nil {
			return f, err
		}
		if n > 0 {
			return f, &ScheduleError{Problem: ProblemTeamBusy, Field: side.field, Team: side.name}
		}
	}
	// A judge assigned earlier stays assigned when they lose the role.
	if m.JudgeID != nil && !sameID(m.JudgeID, before.JudgeID) {
		err := tx.QueryRowContext(ctx, `SELECT coalesce(nullif(a.name, ''), a.email) FROM accounts a
			JOIN account_roles r ON r.account_id = a.id AND r.role = 'judge' WHERE a.id = ? AND a.disabled_at IS NULL`,
			*m.JudgeID).Scan(&f.judge)
		if errors.Is(err, sql.ErrNoRows) {
			return f, problem(ProblemNoJudge, "judge")
		}
		if err != nil {
			return f, err
		}
	}
	if m.StreamerID != nil {
		err := tx.QueryRowContext(ctx, "SELECT name FROM streamers WHERE id = ?", *m.StreamerID).Scan(&f.streamer)
		if errors.Is(err, sql.ErrNoRows) {
			return f, problem(ProblemNoStreamer, "streamer")
		}
		if err != nil {
			return f, err
		}
	}
	return f, nil
}

func (s *Store) CreateScheduledMatch(ctx context.Context, seasonID int64, m MatchSettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		f, err := checkMatch(ctx, tx, seasonID, 0, m, MatchSettings{})
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO matches (season_id, matchday_id, stage, team_a, team_b, scheduled_at, stream_url, vod_url,
			featured, blind_mode, judge_id, edited_at)
			VALUES (?, ?, 'regular', ?, ?, ?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`,
			seasonID, m.MatchdayID, m.TeamA, m.TeamB, m.ScheduledAt, m.StreamURL, m.VodURL, m.Featured, m.BlindMode, m.JudgeID)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := audit(ctx, tx, by, "match.create", f.target(season), f.audit(m)); err != nil {
			return err
		}
		return scheduleStream(ctx, tx, id, m.StreamerID, by)
	})
	return id, err
}

// UpdateScheduledMatch replaces a regular match's settings. Its teams can
// change only while it has no result, games or decks, which belong to them.
func (s *Store) UpdateScheduledMatch(ctx context.Context, id int64, m MatchSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, seasonID, err := scheduleMatch(ctx, tx, id)
		if err != nil {
			return err
		}
		if old.Stage != "regular" {
			return problem(ProblemKnockout, "")
		}
		if m.TeamA != old.TeamA || m.TeamB != old.TeamB {
			switch {
			case old.hasAnyResult():
				return problem(ProblemHasResult, "teamA")
			case old.Games > 0:
				return problem(ProblemHasGames, "teamA")
			case old.Decks > 0:
				return problem(ProblemHasDecks, "teamA")
			}
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		before := factsOf(old)
		after, err := checkMatch(ctx, tx, seasonID, id, m, old.MatchSettings)
		if err != nil {
			return err
		}
		if sameID(m.JudgeID, old.JudgeID) {
			after.judge = before.judge
		}
		diff := changed(before.audit(old.MatchSettings), after.audit(m))
		if len(diff["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE matches SET matchday_id = ?, team_a = ?, team_b = ?, scheduled_at = ?, stream_url = ?, vod_url = ?,
			featured = ?, blind_mode = ?, judge_id = ?, edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
			m.MatchdayID, m.TeamA, m.TeamB, m.ScheduledAt, m.StreamURL, m.VodURL, m.Featured, m.BlindMode, m.JudgeID, id); err != nil {
			return err
		}
		if !sameID(m.StreamerID, old.StreamerID) {
			if err := scheduleStream(ctx, tx, id, m.StreamerID, by); err != nil {
				return err
			}
		}
		if dateText(m.ScheduledAt) != dateText(old.ScheduledAt) || m.MatchdayID != old.MatchdayID {
			if err := supersedeProposals(ctx, tx, "m.id = ?", id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, by, "match.update", after.target(season), diff)
	})
}

// DeleteScheduledMatch removes a regular match nothing was entered for yet,
// not even a result, whose room was never opened.
func (s *Store) DeleteScheduledMatch(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		m, seasonID, err := scheduleMatch(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case m.Stage != "regular":
			return problem(ProblemKnockout, "")
		case m.hasAnyResult():
			return problem(ProblemHasResult, "")
		case m.IsLive:
			return problem(ProblemLive, "")
		case m.Games > 0:
			return problem(ProblemHasGames, "")
		case m.Decks > 0:
			return problem(ProblemHasDecks, "")
		}
		// A reopened dach2027 result clears has_result but keeps its revisions.
		var revisions bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM dach_results WHERE match_id = ?)", id).Scan(&revisions); err != nil {
			return err
		}
		if revisions {
			return problem(ProblemHasResult, "")
		}
		var room bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM room_events WHERE match_id = ?1)
			OR EXISTS (SELECT 1 FROM duel_admin_confirmations WHERE match_id = ?1)`, id).Scan(&room); err != nil {
			return err
		}
		if room {
			return problem(ProblemHasRoom, "")
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM matches WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "match.delete", factsOf(m).target(season), nil)
	})
}

// roundRobin is a single round robin of n teams by the circle method, as
// (home, away) indexes per round: n-1 rounds for an even n, n for an odd one,
// where one team sits out each round. Home games differ by at most one
// between teams.
func roundRobin(n int) [][][2]int {
	m := n + n%2
	ring := make([]int, m)
	for i := range ring {
		ring[i] = i
	}
	if m != n {
		// The bye takes the fixed seat, so the teams all rotate and their
		// home games come out even.
		ring[0] = n
		for i := 1; i < m; i++ {
			ring[i] = i - 1
		}
	}
	rounds := make([][][2]int, 0, m-1)
	for r := range m - 1 {
		round := [][2]int{}
		for i := range m / 2 {
			home, away := ring[i], ring[m-1-i]
			if i == 0 && r%2 == 1 || i%2 == 1 {
				home, away = away, home
			}
			if home < n && away < n {
				round = append(round, [2]int{home, away})
			}
		}
		rounds = append(rounds, round)
		last := ring[m-1]
		copy(ring[2:], ring[1:m-1])
		ring[1] = last
	}
	return rounds
}

type PlannedMatch struct {
	MatchdayID   int64
	MatchdayNo   int
	TeamA, TeamB ScheduleTeam
}

// SchedulePlan is what generating a division's schedule does: the matches it
// creates, the pairings that exist already (Skipped), and those whose planned
// matchday already has one of the two teams (Unplaced, not created).
type SchedulePlan struct {
	Matches  []PlannedMatch
	Skipped  int
	Unplaced []PlannedMatch
	// Set for a season whose format fixes the round robin (dach2027).
	Check *RoundRobinCheck
}

func planSchedule(ctx context.Context, q querier, seasonID int64, division int) (SchedulePlan, error) {
	plan := SchedulePlan{Matches: []PlannedMatch{}, Unplaced: []PlannedMatch{}}
	teams, err := scheduleTeams(ctx, q, seasonID, division)
	if err != nil {
		return plan, err
	}
	if len(teams) < 2 {
		return plan, problem(ProblemTooFewTeams, "division")
	}
	mds, err := matchdaysAdmin(ctx, q, seasonID)
	if err != nil {
		return plan, err
	}
	format, err := seasonCompetitionFormat(ctx, q, seasonID)
	if err != nil {
		return plan, err
	}
	if want := formatTeamsPerDivision(format); want > 0 && len(teams) != want {
		return plan, &ScheduleError{Problem: ProblemTeamCount, Field: "division", Need: want, Have: len(teams)}
	}
	rounds := roundRobin(len(teams))
	if len(mds) < len(rounds) {
		return plan, &ScheduleError{Problem: ProblemTooFewMatchdays, Need: len(rounds), Have: len(mds)}
	}
	type pair struct{ a, b int64 }
	paired := map[pair]bool{}
	busy := map[int64]map[int64]bool{}
	rows, err := q.QueryContext(ctx, "SELECT stage, matchday_id, team_a, team_b FROM matches WHERE season_id = ?", seasonID)
	if err != nil {
		return plan, err
	}
	defer rows.Close()
	for rows.Next() {
		var stage string
		var md sql.NullInt64
		var a, b int64
		if err := rows.Scan(&stage, &md, &a, &b); err != nil {
			return plan, err
		}
		if stage == "regular" {
			paired[pair{min(a, b), max(a, b)}] = true
		}
		if md.Valid {
			if busy[md.Int64] == nil {
				busy[md.Int64] = map[int64]bool{}
			}
			busy[md.Int64][a], busy[md.Int64][b] = true, true
		}
	}
	if err := rows.Err(); err != nil {
		return plan, err
	}
	for r, round := range rounds {
		md := mds[r]
		for _, p := range round {
			a, b := teams[p[0]], teams[p[1]]
			planned := PlannedMatch{md.ID, md.No, a, b}
			switch {
			case paired[pair{min(a.ID, b.ID), max(a.ID, b.ID)}]:
				plan.Skipped++
			case busy[md.ID][a.ID] || busy[md.ID][b.ID]:
				plan.Unplaced = append(plan.Unplaced, planned)
			default:
				plan.Matches = append(plan.Matches, planned)
			}
		}
	}
	if formatTeamsPerDivision(format) > 0 {
		check, err := checkRoundRobin(ctx, q, seasonID, teams, mds[:len(rounds)], plan.Matches)
		if err != nil {
			return plan, err
		}
		plan.Check = &check
	}
	return plan, nil
}

// GenerateSchedule adds a division's single round robin over the season's
// matchdays in number order. It only adds: pairings the season has already
// are skipped, wherever they are, and a pairing whose planned matchday has
// one of its teams already isn't placed. With dryRun nothing is written.
func (s *Store) GenerateSchedule(ctx context.Context, seasonID int64, division int, dryRun bool, by *int64) (SchedulePlan, error) {
	if dryRun {
		if _, err := seasonName(ctx, s.db, seasonID); err != nil {
			return SchedulePlan{}, err
		}
		return planSchedule(ctx, s.db, seasonID, division)
	}
	var plan SchedulePlan
	err := s.Write(ctx, func(tx *sql.Tx) error {
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if plan, err = planSchedule(ctx, tx, seasonID, division); err != nil {
			return err
		}
		format, err := seasonCompetitionFormat(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if c := plan.Check; c != nil {
			switch {
			case c.RelegationPending:
				return problem(ProblemRelegationPending, "")
			case !c.OK():
				return problem(ProblemIncompleteRoundRobin, "")
			}
		}
		if len(plan.Matches) == 0 {
			return nil
		}
		for _, m := range plan.Matches {
			if _, err := tx.ExecContext(ctx, `INSERT INTO matches (season_id, matchday_id, stage, team_a, team_b, edited_at)
				VALUES (?, ?, 'regular', ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`, seasonID, m.MatchdayID, m.TeamA.ID, m.TeamB.ID); err != nil {
				return err
			}
		}
		return audit(ctx, tx, by, "schedule.generate", season+", "+league.DivisionName(division, format == league.FormatDACH2027),
			map[string]any{"created": len(plan.Matches), "skipped": plan.Skipped, "unplaced": len(plan.Unplaced)})
	})
	return plan, err
}

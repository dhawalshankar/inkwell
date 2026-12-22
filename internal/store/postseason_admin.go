package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"inkwell/internal/league"
)

// The admin's playoffs page (/admin/playoffs): semis seeded from the table,
// final and third place from the semis, and the relegation matches from the
// season's relegation plan. Results are entered on the results page.

var (
	ErrNoPlayoffs         = errors.New("division has no playoffs")
	ErrTooFewTeams        = errors.New("too few teams for the postseason")
	ErrStagesTaken        = errors.New("the postseason matches already exist")
	ErrSemisOpen          = errors.New("a semi has no published result yet")
	ErrSemiLevel          = errors.New("a semi is level")
	ErrNoRelegation       = errors.New("the season has no relegation between division 1 and 2")
	ErrNoQualifier        = errors.New("no qualifier team entered")
	ErrManyQualifiers     = errors.New("more than one qualifier team entered")
	ErrNoKnockout         = errors.New("no such postseason match")
	ErrKnockoutPlayed     = errors.New("postseason match has games, decks or a result")
	ErrKnockoutHasNextOne = errors.New("semi is followed by the final or third place match")
)

const (
	RelegationDiv1      = "div1"
	RelegationQualifier = "qualifier"
)

var stageNames = map[string]string{
	"semi1":                "Halbfinale 1",
	"semi2":                "Halbfinale 2",
	"final":                "Finale",
	"third":                "Spiel um Platz 3",
	"div1_relegation":      "Relegation",
	"qualifier_relegation": "Quali-Relegation",
}

// KnockoutAdmin is a playoff or relegation match as the admin sees it: the
// result counts as soon as it is entered, published or not.
type KnockoutAdmin struct {
	ID          int64
	Stage       string
	Division    int
	DACH        bool
	TeamA       league.Team
	TeamB       league.Team
	ScheduledAt *string
	IsLive      bool
	InReview    bool
	Published   bool
	HasResult   bool
	GamesA      int
	GamesB      int
	Deciders    int
	Games       int
	Decks       int
	Imported    bool
	DuelResult
}

// Winner is "a", "b" or "" while there is no result or nobody has won.
func (k KnockoutAdmin) Winner() string {
	if !k.HasResult {
		return ""
	}
	return k.winner(k.GamesA, k.GamesB)
}

// Final says the result is out: entered and published. Before that a final or
// third place match made from it would reveal the winner on public pages.
func (k KnockoutAdmin) Final() bool { return k.HasResult && k.Published }

func (k KnockoutAdmin) loser() league.Team {
	if k.Winner() == "a" {
		return k.TeamB
	}
	return k.TeamA
}

func (k KnockoutAdmin) winnerTeam() league.Team {
	if k.Winner() == "a" {
		return k.TeamA
	}
	return k.TeamB
}

// blocked says why the match can't be deleted, or "": "result" once it has
// games, decks or a result, "next" for a semi the final or third follows.
func (k KnockoutAdmin) blocked(all []KnockoutAdmin) string {
	if k.HasResult || k.Games > 0 || k.Decks > 0 {
		return "result"
	}
	if k.Stage == "semi1" || k.Stage == "semi2" {
		for _, o := range all {
			if o.Division == k.Division && (o.Stage == "final" || o.Stage == "third") {
				return "next"
			}
		}
	}
	return ""
}

type PlayoffDivision struct {
	Division int
	// The table's top four, in table order.
	Seeds []league.StandingRow
	// Regular matches of the division without a published result; the table,
	// and so the seeding, is final once there are none.
	Open    int
	Played  int
	Matches map[string]KnockoutAdmin
	Blocked map[string]string
}

func (d PlayoffDivision) Complete() bool { return d.Open == 0 && d.Played > 0 }

type RelegationAdmin struct {
	// Both Division 1 and 2 exist.
	Available bool
	Open      int
	Played    int
	Plan      league.RelegationPlan
	// The season's teams entered as qualifier teams.
	Qualifiers []league.Team
	Div1       *KnockoutAdmin
	Qualifier  *KnockoutAdmin
	Blocked    map[string]string
}

func (r RelegationAdmin) Complete() bool { return r.Open == 0 && r.Played > 0 }

type PostseasonAdmin struct {
	Divisions  []PlayoffDivision
	Relegation RelegationAdmin
}

func knockoutsAdmin(ctx context.Context, q querier, where string, args ...any) ([]KnockoutAdmin, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT m.id, m.stage, sa.division, m.competition_format IS 'dach2027',
		       ta.slug, ta.name, ta.logo_path IS NOT NULL, tb.slug, tb.name, tb.logo_path IS NOT NULL,
		       m.scheduled_at, m.is_live, m.is_live AND m.in_review, m.published, m.has_result,
		       COALESCE(m.score_a, (SELECT COUNT(*) FROM games g WHERE g.match_id = m.id AND g.winner = 'a')),
		       COALESCE(m.score_b, (SELECT COUNT(*) FROM games g WHERE g.match_id = m.id AND g.winner = 'b')),
		       (SELECT COUNT(DISTINCT g.table_no) FROM games g WHERE g.match_id = m.id AND g.table_no > 3),
		       (SELECT COUNT(*) FROM games g WHERE g.match_id = m.id),
		       (SELECT COUNT(*) FROM deck_submissions d WHERE d.match_id = m.id),
		       m.source_id IS NOT NULL, `+duelColumns+`
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN teams ta ON ta.id = m.team_a
		JOIN teams tb ON tb.id = m.team_b`+duelJoin+`
		WHERE m.stage <> 'regular' AND `+where+`
		ORDER BY m.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnockoutAdmin{}
	for rows.Next() {
		var k KnockoutAdmin
		err := rows.Scan(append([]any{&k.ID, &k.Stage, &k.Division, &k.DACH,
			&k.TeamA.Slug, &k.TeamA.Name, &k.TeamA.HasLogo, &k.TeamB.Slug, &k.TeamB.Name, &k.TeamB.HasLogo,
			&k.ScheduledAt, &k.IsLive, &k.InReview, &k.Published, &k.HasResult,
			&k.GamesA, &k.GamesB, &k.Deciders, &k.Games, &k.Decks, &k.Imported}, k.scanInto()...)...)
		if err != nil {
			return nil, err
		}
		k.HasResult, k.GamesA, k.GamesB = k.score(k.HasResult, k.GamesA, k.GamesB)
		k.Deciders += k.captainDeciders()
		out = append(out, k)
	}
	return out, rows.Err()
}

// openRegular counts each division's regular matches, and those without a
// published result.
func openRegular(ctx context.Context, q querier, seasonID int64) (open, played map[int]int, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT sa.division, COUNT(*), COUNT(CASE WHEN NOT (m.has_result AND m.published) THEN 1 END)
		FROM matches m
		JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		WHERE m.season_id = ? AND m.stage = 'regular' AND sa.division = sb.division
		GROUP BY sa.division`, seasonID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	open, played = map[int]int{}, map[int]int{}
	for rows.Next() {
		var div, all, o int
		if err := rows.Scan(&div, &all, &o); err != nil {
			return nil, nil, err
		}
		open[div], played[div] = o, all-o
	}
	return open, played, rows.Err()
}

func qualifierTeams(ctx context.Context, q querier, seasonID int64) ([]league.Team, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.slug, t.name, t.logo_path IS NOT NULL
		FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? AND st.is_qualifier ORDER BY t.name`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []league.Team{}
	for rows.Next() {
		var t league.Team
		if err := rows.Scan(&t.Slug, &t.Name, &t.HasLogo); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// postseasonAdmin is a season's postseason as it stands. Standings are read
// through s.db: inside Write the transaction holds the write lock, so they
// match what the transaction sees.
func (s *Store) postseasonAdmin(ctx context.Context, q querier, se Season) (PostseasonAdmin, error) {
	var out PostseasonAdmin
	tables, err := s.Standings(ctx, se.ID)
	if err != nil {
		return out, err
	}
	knockouts, err := knockoutsAdmin(ctx, q, "m.season_id = ?", se.ID)
	if err != nil {
		return out, err
	}
	open, played, err := openRegular(ctx, q, se.ID)
	if err != nil {
		return out, err
	}
	rows := map[int][]league.StandingRow{}
	for _, t := range tables {
		rows[t.Division] = t.Rows
		if t.Division > se.Rules.PlayoffDivisions {
			continue
		}
		d := PlayoffDivision{
			Division: t.Division,
			Seeds:    t.Rows[:min(league.PlayoffTeams, len(t.Rows))],
			Open:     open[t.Division], Played: played[t.Division],
			Matches: map[string]KnockoutAdmin{}, Blocked: map[string]string{},
		}
		for _, k := range knockouts {
			if k.Division == t.Division && (k.Stage == "semi1" || k.Stage == "semi2" || k.Stage == "final" || k.Stage == "third") {
				d.Matches[k.Stage] = k
				d.Blocked[k.Stage] = k.blocked(knockouts)
			}
		}
		out.Divisions = append(out.Divisions, d)
	}
	rel := &out.Relegation
	rel.Blocked = map[string]string{}
	div1, div2 := rows[1], rows[2]
	rel.Available = div1 != nil && div2 != nil
	if rel.Available {
		rel.Plan = se.Rules.PlanRelegation(div1, div2)
		rel.Open, rel.Played = open[1]+open[2], played[1]+played[2]
	}
	if rel.Qualifiers, err = qualifierTeams(ctx, q, se.ID); err != nil {
		return out, err
	}
	for _, k := range knockouts {
		switch k.Stage {
		case "div1_relegation":
			rel.Div1 = &k
		case "qualifier_relegation":
			rel.Qualifier = &k
		default:
			continue
		}
		rel.Blocked[k.Stage] = k.blocked(knockouts)
	}
	return out, nil
}

func (s *Store) PostseasonAdmin(ctx context.Context, se Season) (PostseasonAdmin, error) {
	return s.postseasonAdmin(ctx, s.db, se)
}

type newKnockout struct {
	stage        string
	teamA, teamB league.Team
}

func pairing(a, b league.Team) string { return a.Name + " – " + b.Name }

func insertKnockouts(ctx context.Context, tx *sql.Tx, seasonID int64, list []newKnockout) (map[string]any, error) {
	detail := map[string]any{}
	for _, k := range list {
		_, err := tx.ExecContext(ctx, `INSERT INTO matches (season_id, stage, team_a, team_b, edited_at)
			VALUES (?, ?, (SELECT id FROM teams WHERE slug = ?), (SELECT id FROM teams WHERE slug = ?),
			strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`,
			seasonID, k.stage, k.teamA.Slug, k.teamB.Slug)
		if err != nil {
			return nil, err
		}
		detail[k.stage] = pairing(k.teamA, k.teamB)
	}
	return detail, nil
}

func (s *Store) playoffDivision(ctx context.Context, tx *sql.Tx, se Season, division int) (PlayoffDivision, error) {
	ps, err := s.postseasonAdmin(ctx, tx, se)
	if err != nil {
		return PlayoffDivision{}, err
	}
	for _, d := range ps.Divisions {
		if d.Division == division {
			return d, nil
		}
	}
	return PlayoffDivision{}, ErrNoPlayoffs
}

func divisionTarget(season string, division int) string {
	return fmt.Sprintf("%s, Division %d", season, division)
}

// SeedPlayoffs creates a division's semis from its table: 1 against 4 and 2
// against 3, the higher seed as team A. Only missing semis are created.
func (s *Store) SeedPlayoffs(ctx context.Context, se Season, division int, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := refuseDachPlayoffs(ctx, tx, se.ID); err != nil {
			return err
		}
		d, err := s.playoffDivision(ctx, tx, se, division)
		if err != nil {
			return err
		}
		if len(d.Seeds) < league.PlayoffTeams {
			return ErrTooFewTeams
		}
		seed := func(n int) league.Team { return d.Seeds[n-1].Team }
		var list []newKnockout
		for _, k := range []newKnockout{{"semi1", seed(1), seed(4)}, {"semi2", seed(2), seed(3)}} {
			if _, ok := d.Matches[k.stage]; !ok {
				list = append(list, k)
			}
		}
		if len(list) == 0 {
			return ErrStagesTaken
		}
		detail, err := insertKnockouts(ctx, tx, se.ID, list)
		if err != nil {
			return err
		}
		if !d.Complete() {
			detail["provisional"] = true
		}
		return audit(ctx, tx, by, "playoffs.seed", divisionTarget(se.Name, division), detail)
	})
}

// AdvancePlayoffs creates the final (the semis' winners) and the third place
// match (their losers) once both semis have a published result, semi 1's
// team as team A as in the demo seed. Only missing ones are created.
func (s *Store) AdvancePlayoffs(ctx context.Context, se Season, division int, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := refuseDachPlayoffs(ctx, tx, se.ID); err != nil {
			return err
		}
		d, err := s.playoffDivision(ctx, tx, se, division)
		if err != nil {
			return err
		}
		semi1, ok1 := d.Matches["semi1"]
		semi2, ok2 := d.Matches["semi2"]
		if !ok1 || !ok2 || !semi1.Final() || !semi2.Final() {
			return ErrSemisOpen
		}
		if semi1.Winner() == "" || semi2.Winner() == "" {
			return ErrSemiLevel
		}
		var list []newKnockout
		for _, k := range []newKnockout{
			{"final", semi1.winnerTeam(), semi2.winnerTeam()},
			{"third", semi1.loser(), semi2.loser()},
		} {
			if _, ok := d.Matches[k.stage]; !ok {
				list = append(list, k)
			}
		}
		if len(list) == 0 {
			return ErrStagesTaken
		}
		detail, err := insertKnockouts(ctx, tx, se.ID, list)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "playoffs.advance", divisionTarget(se.Name, division), detail)
	})
}

// CreateRelegation creates a relegation match from the season's plan: kind
// RelegationDiv1 pairs Division 1's spot (team A) with Division 2's,
// RelegationQualifier Division 2's spot (team A) with the qualifier team.
func (s *Store) CreateRelegation(ctx context.Context, se Season, kind string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := refuseTransitionRelegation(ctx, tx, se.ID); err != nil {
			return err
		}
		ps, err := s.postseasonAdmin(ctx, tx, se)
		if err != nil {
			return err
		}
		rel := ps.Relegation
		if !rel.Available {
			return ErrNoRelegation
		}
		var k newKnockout
		switch kind {
		case RelegationDiv1:
			if rel.Div1 != nil {
				return ErrStagesTaken
			}
			if rel.Plan.RelegationUpper == nil || rel.Plan.RelegationLower == nil {
				return ErrTooFewTeams
			}
			k = newKnockout{"div1_relegation", rel.Plan.RelegationUpper.Team, rel.Plan.RelegationLower.Team}
		case RelegationQualifier:
			if rel.Qualifier != nil {
				return ErrStagesTaken
			}
			if rel.Plan.QualifierRelegation == nil {
				return ErrTooFewTeams
			}
			switch len(rel.Qualifiers) {
			case 0:
				return ErrNoQualifier
			case 1:
			default:
				return ErrManyQualifiers
			}
			k = newKnockout{"qualifier_relegation", rel.Plan.QualifierRelegation.Team, rel.Qualifiers[0]}
		default:
			return ErrNoRelegation
		}
		if _, err := insertKnockouts(ctx, tx, se.ID, []newKnockout{k}); err != nil {
			return err
		}
		detail := map[string]any{"match": pairing(k.teamA, k.teamB)}
		if !rel.Complete() {
			detail["provisional"] = true
		}
		return audit(ctx, tx, by, "playoffs.relegation", se.Name+", "+stageNames[k.stage], detail)
	})
}

func knockoutAdmin(ctx context.Context, q querier, id int64) (KnockoutAdmin, int64, error) {
	var seasonID int64
	err := q.QueryRowContext(ctx, "SELECT season_id FROM matches WHERE id = ? AND stage <> 'regular'", id).Scan(&seasonID)
	if errors.Is(err, sql.ErrNoRows) {
		return KnockoutAdmin{}, 0, ErrNoKnockout
	}
	if err != nil {
		return KnockoutAdmin{}, 0, err
	}
	list, err := knockoutsAdmin(ctx, q, "m.season_id = ?", seasonID)
	if err != nil {
		return KnockoutAdmin{}, 0, err
	}
	for _, k := range list {
		if k.ID == id {
			return k, seasonID, nil
		}
	}
	return KnockoutAdmin{}, 0, ErrNoKnockout
}

// KnockoutAdmin is one postseason match and why it can't be deleted ("" if
// it can).
func (s *Store) KnockoutAdmin(ctx context.Context, id int64) (KnockoutAdmin, string, error) {
	k, seasonID, err := knockoutAdmin(ctx, s.db, id)
	if err != nil {
		return k, "", err
	}
	all, err := knockoutsAdmin(ctx, s.db, "m.season_id = ?", seasonID)
	if err != nil {
		return k, "", err
	}
	return k, k.blocked(all), nil
}

func knockoutTarget(season string, k KnockoutAdmin) string {
	stage := stageNames[k.Stage]
	if k.Stage != "div1_relegation" && k.Stage != "qualifier_relegation" {
		stage = league.DivisionName(k.Division, k.DACH) + ", " + stage
	}
	return season + ", " + stage + ": " + pairing(k.TeamA, k.TeamB)
}

func dateText(at *string) string {
	if at == nil {
		return "–"
	}
	return *at
}

// ScheduleKnockout sets when a postseason match is played (RFC 3339, nil for
// not yet).
func (s *Store) ScheduleKnockout(ctx context.Context, id int64, at *string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		k, seasonID, err := knockoutAdmin(ctx, tx, id)
		if err != nil {
			return err
		}
		if dateText(k.ScheduledAt) == dateText(at) {
			return nil
		}
		if err := checkChampionshipDay(ctx, tx, id, at); err != nil {
			return err
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE matches SET scheduled_at = ?,
			edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, at, id); err != nil {
			return err
		}
		if err := supersedeProposals(ctx, tx, "m.id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "playoffs.update", knockoutTarget(season, k),
			changed(map[string]any{"scheduledAt": dateText(k.ScheduledAt)}, map[string]any{"scheduledAt": dateText(at)}))
	})
}

// DeleteKnockout removes a postseason match that has no games, decks or
// result yet, and for a semi no final or third place match after it.
func (s *Store) DeleteKnockout(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		k, seasonID, err := knockoutAdmin(ctx, tx, id)
		if err != nil {
			return err
		}
		if handled, err := deleteChampionshipMatch(ctx, tx, k, seasonID, by); handled || err != nil {
			return err
		}
		all, err := knockoutsAdmin(ctx, tx, "m.season_id = ?", seasonID)
		if err != nil {
			return err
		}
		switch k.blocked(all) {
		case "result":
			return ErrKnockoutPlayed
		case "next":
			return ErrKnockoutHasNextOne
		}
		season, err := seasonName(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM matches WHERE id = ?", id); err != nil {
			return err
		}
		var detail map[string]any
		if released, err := releaseFixtureEntries(ctx, tx, seasonID); err != nil {
			return err
		} else if len(released) > 0 {
			detail = map[string]any{"released": released}
		}
		return audit(ctx, tx, by, "playoffs.delete", knockoutTarget(season, k), detail)
	})
}

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"inkwell/internal/league"
)

// The move from one season into the next (/admin/uebergang, season-4.md §2):
// freeze the source season's complete regular-season tables, enter the
// qualifier's official ranking, record both relegation ties, then publish
// next season's divisions once, in one transaction.

var (
	ErrNoTransition        = errors.New("no such league transition")
	ErrTransitionExists    = errors.New("a transition from or into this season exists already")
	ErrTransitionPublished = errors.New("the transition is published")
	ErrTransitionSeasons   = errors.New("a transition needs two different seasons")
	ErrSourceIncomplete    = errors.New("the source season's regular season isn't complete")
	ErrSourceUnsupported   = errors.New("standings of this source format can't be frozen yet")
	ErrSourceHeld          = errors.New("a league duel of the source season is held for a league decision")
	ErrExpansionDone       = errors.New("the 2027 expansion happens once, before any other transition")
	ErrQualifierFinalized  = errors.New("the qualifier ranking is finalized")
	ErrQualifierNotFinal   = errors.New("the qualifier ranking isn't finalized")
	ErrQualifierShort      = errors.New("the qualifier ranking has too few teams")
	ErrQualifierTeamTwice  = errors.New("a team is ranked twice or plays in the frozen tables")
	ErrUnknownTeam         = errors.New("no such team")
	ErrUnknownTie          = errors.New("no such relegation tie")
	ErrTieRecorded         = errors.New("the qualifier's relegation tie has a result")
	ErrTiesOpen            = errors.New("a relegation tie has no result")
	ErrTransitionConflicts = errors.New("the target season has entries that contradict the transition")
	ErrTransitionAmbiguous = errors.New("the frozen tables don't decide every position the transition needs")
)

type frozenRow struct {
	Rank       int   `json:"rank"`
	TeamID     int64 `json:"teamId"`
	Points     int   `json:"points"`
	Played     int   `json:"played"`
	Wins       int   `json:"wins"`
	Draws      int   `json:"draws"`
	Losses     int   `json:"losses"`
	GameWins   int   `json:"gameWins"`
	GameLosses int   `json:"gameLosses"`
	// A dach2027 source's duel columns (§5.3), kept so the frozen ranking
	// can be retraced; a legacy source has none.
	TableWins   int  `json:"tableWins,omitempty"`
	TableDraws  int  `json:"tableDraws,omitempty"`
	TableLosses int  `json:"tableLosses,omitempty"`
	NoShows     int  `json:"noShows,omitempty"`
	Deduction   int  `json:"pointDeduction,omitempty"`
	Unresolved  bool `json:"unresolved,omitempty"`
	slug        string
}

type frozenTables struct {
	Division1 []frozenRow `json:"division1"`
	Division2 []frozenRow `json:"division2"`
}

// rows are division's frozen rows as CheckTransitionTables reads them.
func (f frozenTables) rows(division int) []league.StandingRow {
	src := f.Division1
	if division == 2 {
		src = f.Division2
	}
	out := make([]league.StandingRow, len(src))
	for i, r := range src {
		out[i] = league.StandingRow{Rank: r.Rank, Team: league.Team{Slug: r.slug}}
	}
	return out
}

func freezeRow(r league.StandingRow, ids map[string]int64) frozenRow {
	return frozenRow{Rank: r.Rank, TeamID: ids[r.Team.Slug], Points: r.Points, Played: r.Played,
		Wins: r.Wins, Draws: r.Draws, Losses: r.Losses, GameWins: r.GameWins, GameLosses: r.GameLosses, slug: r.Team.Slug}
}

// legacySourceTables are a legacy season's regular-season tables once every
// match has a published result.
func (s *Store) legacySourceTables(ctx context.Context, tx querier, from int64, ids map[string]int64) (frozenTables, error) {
	var out frozenTables
	open, played, err := openRegular(ctx, tx, from)
	if err != nil {
		return out, err
	}
	if open[1]+open[2] > 0 || played[1] == 0 || played[2] == 0 {
		return out, ErrSourceIncomplete
	}
	tables, err := s.Standings(ctx, from)
	if err != nil {
		return out, err
	}
	for _, t := range tables {
		rows := make([]frozenRow, len(t.Rows))
		for i, r := range t.Rows {
			rows[i] = freezeRow(r, ids)
		}
		switch t.Division {
		case 1:
			out.Division1 = rows
		case 2:
			out.Division2 = rows
		}
	}
	return out, nil
}

// dachSourceTables are a dach2027 season's league tables under the league's
// decided policy (§5.3), once every regular duel has a current result and none
// is held for a league decision. Ranks the criteria leave level stay shared,
// so CheckTransitionTables refuses them at a cut.
func (s *Store) dachSourceTables(ctx context.Context, tx querier, from int64, ids map[string]int64) (frozenTables, error) {
	var out frozenTables
	var open, played1, played2 int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(CASE WHEN NOT current THEN 1 END),
		       count(CASE WHEN current AND division = 1 THEN 1 END),
		       count(CASE WHEN current AND division = 2 THEN 1 END)
		FROM (SELECT sa.division, m.competition_format = 'dach2027' AND EXISTS (
		          SELECT 1 FROM dach_results r WHERE r.match_id = m.id AND r.superseded_at IS NULL) AS current
		      FROM matches m
		      JOIN season_teams sa ON sa.season_id = m.season_id AND sa.team_id = m.team_a
		      JOIN season_teams sb ON sb.season_id = m.season_id AND sb.team_id = m.team_b
		      WHERE m.season_id = ? AND m.stage = 'regular' AND sa.division = sb.division)`, from).Scan(&open, &played1, &played2); err != nil {
		return out, err
	}
	if open > 0 || played1 == 0 || played2 == 0 {
		return out, ErrSourceIncomplete
	}
	tables, held, err := s.DachStandings(ctx, from, league.DefaultDACH2027Policy())
	if err != nil {
		return out, err
	}
	if len(held) > 0 {
		return out, fmt.Errorf("%w: %d", ErrSourceHeld, len(held))
	}
	for _, t := range tables {
		rows := make([]frozenRow, len(t.Rows))
		for i, r := range t.Rows {
			f := freezeRow(r.StandingRow, ids)
			f.TableWins, f.TableDraws, f.TableLosses, f.NoShows = r.TableWins, r.TableDraws, r.TableLosses, r.NoShows
			f.Deduction, f.Unresolved = r.PointDeduction, r.Unresolved
			rows[i] = f
		}
		switch t.Division {
		case 1:
			out.Division1 = rows
		case 2:
			out.Division2 = rows
		}
	}
	return out, nil
}

// TransitionTeam is a team as the transition pages show it, by its current
// slug and name.
type TransitionTeam struct {
	ID   int64
	Slug string
	Name string
}

// TransitionTie is a relegation tie with its recorded result, if any.
type TransitionTie struct {
	league.RelegationTie
	Recorded bool
	Score    league.TieScore
	Winner   string
	// The official's reason when the tie was level; empty otherwise.
	Ruling     string
	RecordedAt string
}

// Why a transition can't be published yet.
const (
	BlockAmbiguous = "ambiguous" // a shared rank at a cut of the frozen tables
	BlockQualifier = "qualifier" // the qualifier ranking isn't finalized
	BlockTies      = "ties"      // a relegation tie has no result
	BlockConflicts = "conflicts" // target season entries contradict the result
)

type TransitionAdmin struct {
	ID        int64
	Kind      league.TransitionKind
	From, To  Season
	FrozenAt  string
	Division1 []league.StandingRow
	Division2 []league.StandingRow
	Qualifier []TransitionTeam
	Needed    int
	FinalAt   *string
	Preview   *league.TransitionPreview
	Ties      []TransitionTie
	Result    *league.TransitionResult
	Conflicts []string
	Blockers  []string
	Published *string
	// Set when the source season's tables changed after the freeze.
	Stale     *TransitionStale
	teams     map[string]TransitionTeam
	teamsByID map[int64]TransitionTeam
}

// Team is the slug's team as of the transition, for names in previews.
func (t TransitionAdmin) Team(slug string) TransitionTeam { return t.teams[slug] }

// CreateTransition freezes from's complete regular-season tables as the
// source of the transition into to. The kind follows the seasons' formats.
func (s *Store) CreateTransition(ctx context.Context, from, to int64, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if from == to {
			return ErrTransitionSeasons
		}
		fromFormat, err := seasonCompetitionFormat(ctx, tx, from)
		if err != nil {
			return err
		}
		toFormat, err := seasonCompetitionFormat(ctx, tx, to)
		if err != nil {
			return err
		}
		kind, err := league.TransitionBetween(fromFormat, toFormat)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM league_transitions
			WHERE from_season_id = ? OR to_season_id = ?)`, from, to).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrTransitionExists
		}
		if kind == league.TransitionExpansion2027 {
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM league_transitions)").Scan(&exists); err != nil {
				return err
			}
			if exists {
				return ErrExpansionDone
			}
		}
		ids, err := seasonTeamIDs(ctx, tx, from)
		if err != nil {
			return err
		}
		var tables frozenTables
		switch fromFormat {
		case league.FormatLegacy:
			tables, err = s.legacySourceTables(ctx, tx, from, ids)
		case league.FormatDACH2027:
			tables, err = s.dachSourceTables(ctx, tx, from, ids)
		default:
			err = ErrSourceUnsupported
		}
		if err != nil {
			return err
		}
		if err := league.CheckTransitionTables(kind, tables.rows(1), tables.rows(2)); err != nil {
			return err
		}
		snapshot, err := json.Marshal(tables)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO league_transitions (from_season_id, to_season_id, kind, standings, frozen_by)
			VALUES (?, ?, ?, ?, ?)`, from, to, string(kind), string(snapshot), by)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		target, err := transitionTarget(ctx, tx, from, to)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "transition.freeze", target, map[string]any{"kind": string(kind)})
	})
	return id, err
}

func transitionTarget(ctx context.Context, q querier, from, to int64) (string, error) {
	a, err := seasonName(ctx, q, from)
	if err != nil {
		return "", err
	}
	b, err := seasonName(ctx, q, to)
	if err != nil {
		return "", err
	}
	return a + " → " + b, nil
}

// TransitionFrom is the transition out of a season, or nil.
func (s *Store) TransitionFrom(ctx context.Context, from int64) (*TransitionAdmin, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM league_transitions WHERE from_season_id = ?", from).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t, err := s.Transition(ctx, id)
	return &t, err
}

func (s *Store) Transition(ctx context.Context, id int64) (TransitionAdmin, error) {
	t, err := transitionAdmin(ctx, s.db, id)
	if err != nil {
		return t, err
	}
	return t, s.withStale(ctx, s.db, &t)
}

func transitionAdmin(ctx context.Context, q querier, id int64) (TransitionAdmin, error) {
	var t TransitionAdmin
	var kind, snapshot string
	err := q.QueryRowContext(ctx, `SELECT lt.id, lt.kind, lt.standings, lt.frozen_at, lt.qualifier_finalized_at, lt.published_at,
		lt.from_season_id, lt.to_season_id
		FROM league_transitions lt WHERE lt.id = ?`, id).Scan(&t.ID, &kind, &snapshot, &t.FrozenAt, &t.FinalAt, &t.Published,
		&t.From.ID, &t.To.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoTransition
	}
	if err != nil {
		return t, err
	}
	t.Kind = league.TransitionKind(kind)
	t.Needed = t.Kind.QualifierPlaces()
	for _, se := range []*Season{&t.From, &t.To} {
		if *se, err = scanSeason(q.QueryRowContext(ctx, "SELECT "+seasonColumns+" FROM seasons WHERE id = ?", se.ID)); err != nil {
			return t, err
		}
	}
	var frozen frozenTables
	if err := json.Unmarshal([]byte(snapshot), &frozen); err != nil {
		return t, fmt.Errorf("league_transitions.standings of %d: %w", id, err)
	}

	t.teams, t.teamsByID = map[string]TransitionTeam{}, map[int64]TransitionTeam{}
	rows, err := q.QueryContext(ctx, `SELECT id, slug, name FROM teams WHERE id IN (
		SELECT value ->> 'teamId' FROM json_each(?1, '$.division1')
		UNION SELECT value ->> 'teamId' FROM json_each(?1, '$.division2')
		UNION SELECT team_id FROM transition_qualifier_places WHERE transition_id = ?2)`, snapshot, id)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var tt TransitionTeam
		if err := rows.Scan(&tt.ID, &tt.Slug, &tt.Name); err != nil {
			return t, err
		}
		t.teams[tt.Slug], t.teamsByID[tt.ID] = tt, tt
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	thaw := func(rows []frozenRow) ([]league.StandingRow, error) {
		out := make([]league.StandingRow, len(rows))
		for i, r := range rows {
			tt, ok := t.teamsByID[r.TeamID]
			if !ok {
				return nil, fmt.Errorf("transition %d: team %d of the frozen tables is gone", id, r.TeamID)
			}
			out[i] = league.StandingRow{Rank: r.Rank, Team: league.Team{Slug: tt.Slug, Name: tt.Name}, Points: r.Points,
				Played: r.Played, Wins: r.Wins, Draws: r.Draws, Losses: r.Losses, GameWins: r.GameWins, GameLosses: r.GameLosses,
				Form: []league.Result{}}
		}
		return out, nil
	}
	if t.Division1, err = thaw(frozen.Division1); err != nil {
		return t, err
	}
	if t.Division2, err = thaw(frozen.Division2); err != nil {
		return t, err
	}

	qrows, err := q.QueryContext(ctx, "SELECT team_id FROM transition_qualifier_places WHERE transition_id = ? ORDER BY position", id)
	if err != nil {
		return t, err
	}
	defer qrows.Close()
	for qrows.Next() {
		var teamID int64
		if err := qrows.Scan(&teamID); err != nil {
			return t, err
		}
		t.Qualifier = append(t.Qualifier, t.teamsByID[teamID])
	}
	if err := qrows.Err(); err != nil {
		return t, err
	}

	if err := league.CheckTransitionTables(t.Kind, t.Division1, t.Division2); err != nil {
		t.Blockers = append(t.Blockers, BlockAmbiguous)
		return t, nil
	}
	if t.FinalAt == nil {
		t.Blockers = append(t.Blockers, BlockQualifier)
		return t, nil
	}
	p, err := t.preview()
	if err != nil {
		return t, err
	}
	t.Preview = &p

	recorded := map[string]TransitionTie{}
	trows, err := q.QueryContext(ctx, `SELECT tie, tables_upper, tables_lower, games_upper, games_lower, no_show_team_id,
		winner_team_id, coalesce(ruling, ''), recorded_at FROM transition_ties WHERE transition_id = ?`, id)
	if err != nil {
		return t, err
	}
	defer trows.Close()
	for trows.Next() {
		var tie TransitionTie
		var noShow sql.NullInt64
		var winner int64
		if err := trows.Scan(&tie.ID, &tie.Score.TablesUpper, &tie.Score.TablesLower, &tie.Score.GamesUpper, &tie.Score.GamesLower,
			&noShow, &winner, &tie.Ruling, &tie.RecordedAt); err != nil {
			return t, err
		}
		if noShow.Valid {
			tie.Score.NoShow = t.teamsByID[noShow.Int64].Slug
		}
		tie.Winner = t.teamsByID[winner].Slug
		recorded[tie.ID] = tie
	}
	if err := trows.Err(); err != nil {
		return t, err
	}
	winners := map[string]string{}
	for _, rt := range p.Ties {
		tie := TransitionTie{RelegationTie: rt}
		if r, ok := recorded[rt.ID]; ok {
			tie.Recorded, tie.Score, tie.Winner, tie.Ruling, tie.RecordedAt = true, r.Score, r.Winner, r.Ruling, r.RecordedAt
			winners[rt.ID] = r.Winner
		}
		t.Ties = append(t.Ties, tie)
	}
	if len(winners) < len(p.Ties) {
		t.Blockers = append(t.Blockers, BlockTies)
		return t, nil
	}
	res, err := p.Resolve(winners)
	if err != nil {
		return t, err
	}
	t.Result = &res
	if t.Published == nil {
		if t.Conflicts, err = t.targetConflicts(ctx, q); err != nil {
			return t, err
		}
		if len(t.Conflicts) > 0 {
			t.Blockers = append(t.Blockers, BlockConflicts)
		}
	}
	return t, nil
}

func (t TransitionAdmin) preview() (league.TransitionPreview, error) {
	qualifier := make([]string, len(t.Qualifier))
	for i, q := range t.Qualifier {
		qualifier[i] = q.Slug
	}
	return league.PreviewTransition(t.Kind, league.TransitionInput{Division1: t.Division1, Division2: t.Division2, Qualifier: qualifier})
}

// targetConflicts are the target season's entries the result contradicts: a
// team entered in another division, as a qualifier team, or not part of next
// season's divisions at all.
func (t TransitionAdmin) targetConflicts(ctx context.Context, q querier) ([]string, error) {
	want := map[string]int{}
	for _, slug := range t.Result.Division1 {
		want[slug] = 1
	}
	for _, slug := range t.Result.Division2 {
		want[slug] = 2
	}
	ties := t.tieTeamIDs()
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.slug, t.name, st.division, st.is_qualifier
		FROM season_teams st JOIN teams t ON t.id = st.team_id WHERE st.season_id = ? ORDER BY t.name`, t.To.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var teamID int64
		var slug, name string
		var division int
		var qualifier bool
		if err := rows.Scan(&teamID, &slug, &name, &division, &qualifier); err != nil {
			return nil, err
		}
		if qualifier && ties[teamID] {
			continue
		}
		if want[slug] != division || qualifier {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

func (s *Store) writeTransition(ctx context.Context, id int64, fn func(*sql.Tx, TransitionAdmin) error) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		t, err := transitionAdmin(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.Published != nil {
			return ErrTransitionPublished
		}
		return fn(tx, t)
	})
}

func (t TransitionAdmin) target() string { return t.From.Name + " → " + t.To.Name }

// SetTransitionQualifier replaces the qualifier ranking, best first, by team
// slug. finalize makes it official: it then needs every rank the transition
// uses and stays until ReopenTransitionQualifier.
func (s *Store) SetTransitionQualifier(ctx context.Context, id int64, slugs []string, finalize bool, by *int64) error {
	return s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		if t.FinalAt != nil {
			return ErrQualifierFinalized
		}
		inTables := map[string]bool{}
		for _, r := range slices.Concat(t.Division1, t.Division2) {
			inTables[r.Team.Slug] = true
		}
		ids := make([]int64, len(slugs))
		seen := map[string]bool{}
		for i := range slugs {
			slugs[i] = strings.TrimSpace(slugs[i])
			slug := slugs[i]
			if seen[slug] || inTables[slug] {
				return fmt.Errorf("%w: %s", ErrQualifierTeamTwice, slug)
			}
			seen[slug] = true
			err := tx.QueryRowContext(ctx, "SELECT id FROM teams WHERE slug = ?", slug).Scan(&ids[i])
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: %s", ErrUnknownTeam, slug)
			}
			if err != nil {
				return err
			}
		}
		if finalize && len(slugs) < t.Needed {
			return ErrQualifierShort
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM transition_qualifier_places WHERE transition_id = ?", id); err != nil {
			return err
		}
		for i, teamID := range ids {
			if _, err := tx.ExecContext(ctx, `INSERT INTO transition_qualifier_places (transition_id, position, team_id)
				VALUES (?, ?, ?)`, id, i+1, teamID); err != nil {
				return err
			}
		}
		if finalize {
			if _, err := tx.ExecContext(ctx, `UPDATE league_transitions SET qualifier_finalized_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
				qualifier_finalized_by = ? WHERE id = ?`, by, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, by, "transition.qualifier", t.target(), map[string]any{"ranking": slugs, "finalized": finalize})
	})
}

// ReopenTransitionQualifier takes back the ranking's finalization, as long as
// the tie it decides has no result.
func (s *Store) ReopenTransitionQualifier(ctx context.Context, id int64, by *int64) error {
	return s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		if t.FinalAt == nil {
			return nil
		}
		for _, tie := range t.Ties {
			if tie.ID == league.TieDivision2Qualifier && tie.Recorded {
				return ErrTieRecorded
			}
		}
		if err := qualifierFixture(ctx, tx, t); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE league_transitions SET qualifier_finalized_at = NULL, qualifier_finalized_by = NULL
			WHERE id = ?`, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "transition.qualifier.reopen", t.target(), nil)
	})
}

// RecordTransitionTie enters or corrects a relegation tie's result. A tie level
// on tables and games needs ruling (league.ErrTieLevel); a decided one refuses it.
func (s *Store) RecordTransitionTie(ctx context.Context, id int64, tieID string, score league.TieScore, ruling *league.TieRuling, by *int64) error {
	return s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		if t.Preview == nil {
			if slices.Contains(t.Blockers, BlockAmbiguous) {
				return ErrTransitionAmbiguous
			}
			return ErrQualifierNotFinal
		}
		i := slices.IndexFunc(t.Ties, func(tie TransitionTie) bool { return tie.ID == tieID })
		if i < 0 {
			return ErrUnknownTie
		}
		tie := t.Ties[i]
		d, err := decideTransitionTie(ctx, tx, t, tie, score, ruling)
		if err != nil {
			return err
		}
		score, winner, reason := d.score, d.winner, d.reason
		var noShow *int64
		if score.NoShow != "" {
			id := t.teams[score.NoShow].ID
			noShow = &id
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO transition_ties (transition_id, tie, tables_upper, tables_lower,
			games_upper, games_lower, no_show_team_id, winner_team_id, ruling, recorded_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (transition_id, tie) DO UPDATE SET tables_upper = excluded.tables_upper, tables_lower = excluded.tables_lower,
				games_upper = excluded.games_upper, games_lower = excluded.games_lower, no_show_team_id = excluded.no_show_team_id,
				winner_team_id = excluded.winner_team_id, ruling = excluded.ruling, recorded_by = excluded.recorded_by,
				recorded_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`,
			id, tieID, score.TablesUpper, score.TablesLower, score.GamesUpper, score.GamesLower, noShow,
			t.teams[winner].ID, reason, by); err != nil {
			return err
		}
		detail := map[string]any{"tie": tieID, "upper": tie.Upper.Team, "lower": tie.Lower.Team, "score": score, "winner": winner}
		if reason != nil {
			detail["ruling"] = *reason
		}
		maps.Copy(detail, d.audit)
		if tie.Recorded {
			detail["was"] = tie.Winner
		}
		return audit(ctx, tx, by, "transition.tie", t.target(), detail)
	})
}

// ClearTransitionTie removes a tie's result.
func (s *Store) ClearTransitionTie(ctx context.Context, id int64, tieID string, by *int64) error {
	if tieID != league.TieDivision1Division2 && tieID != league.TieDivision2Qualifier {
		return ErrUnknownTie
	}
	return s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM transition_ties WHERE transition_id = ? AND tie = ?", id, tieID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return audit(ctx, tx, by, "transition.tie.clear", t.target(), map[string]any{"tie": tieID})
	})
}

// DiscardTransition removes an unpublished transition, such as one frozen
// before a late correction of the source season, so it can be frozen anew.
func (s *Store) DiscardTransition(ctx context.Context, id int64, by *int64) error {
	return s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM league_transitions WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "transition.discard", t.target(), nil)
	})
}

// TransitionPublished is what PublishTransition entered into the target season.
type TransitionPublished struct {
	Entered, Kept int
}

// PublishTransition enters next season's two divisions into the target season
// in one transaction, exactly once. Entries already right are kept; any
// contradicting entry refuses the whole publication.
func (s *Store) PublishTransition(ctx context.Context, id int64, by *int64) (TransitionPublished, error) {
	var out TransitionPublished
	err := s.writeTransition(ctx, id, func(tx *sql.Tx, t TransitionAdmin) error {
		switch {
		case slices.Contains(t.Blockers, BlockAmbiguous):
			return ErrTransitionAmbiguous
		case slices.Contains(t.Blockers, BlockQualifier):
			return ErrQualifierNotFinal
		case slices.Contains(t.Blockers, BlockTies):
			return ErrTiesOpen
		case slices.Contains(t.Blockers, BlockConflicts):
			return fmt.Errorf("%w: %s", ErrTransitionConflicts, strings.Join(t.Conflicts, ", "))
		case t.Result == nil:
			return ErrTiesOpen
		}
		// A stale snapshot needs a new freeze, which drops the ties anyway.
		if err := s.checkTransitionFresh(ctx, tx, t); err != nil {
			return err
		}
		if err := checkTransitionTieMatches(ctx, tx, t); err != nil {
			return err
		}
		res := *t.Result
		ties := t.tieTeamIDs()
		reactivated := []string{}
		teamsPerDivision := formatTeamsPerDivision(league.FormatDACH2027)
		all := slices.Concat(res.Division1, res.Division2)
		if len(res.Division1) != teamsPerDivision || len(res.Division2) != teamsPerDivision ||
			len(slices.Compact(slices.Sorted(slices.Values(all)))) != len(all) {
			return fmt.Errorf("transition %d: result of %d and %d teams, want %d distinct each", id,
				len(res.Division1), len(res.Division2), teamsPerDivision)
		}
		for _, list := range []struct {
			division int
			slugs    []string
		}{{1, res.Division1}, {2, res.Division2}} {
			for _, slug := range list.slugs {
				tt, ok := t.teams[slug]
				if !ok {
					return fmt.Errorf("transition %d: unknown team %s", id, slug)
				}
				r, err := tx.ExecContext(ctx, `INSERT INTO season_teams (season_id, team_id, division, is_qualifier, edited_at)
					VALUES (?, ?, ?, 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) ON CONFLICT DO NOTHING`, t.To.ID, tt.ID, list.division)
				if err != nil {
					return err
				}
				n, err := r.RowsAffected()
				if err != nil {
					return err
				}
				if n == 0 && ties[tt.ID] {
					// The team's entry for its relegation duel becomes its division entry.
					r, err := tx.ExecContext(ctx, `UPDATE season_teams SET division = ?, is_qualifier = 0,
						edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE season_id = ? AND team_id = ? AND is_qualifier`,
						list.division, t.To.ID, tt.ID)
					if err != nil {
						return err
					}
					if n, err = r.RowsAffected(); err != nil {
						return err
					}
				}
				if n == 1 {
					if err := checkEntryManagers(ctx, tx, t.To.ID, tt.ID, tt.Name, time.Now()); err != nil {
						return err
					}
					out.Entered++
				} else {
					out.Kept++
				}
				r, err = tx.ExecContext(ctx, "UPDATE teams SET active = 1 WHERE id = ? AND NOT active", tt.ID)
				if err != nil {
					return err
				}
				if n, err := r.RowsAffected(); err != nil {
					return err
				} else if n == 1 {
					reactivated = append(reactivated, slug)
				}
			}
		}
		// What is left as a relegation entry belongs to a tie team leaving the
		// league: it keeps the entry its duel was played under.
		args, in := []any{t.To.ID}, []string{}
		for teamID := range ties {
			args = append(args, teamID)
			in = append(in, fmt.Sprintf("?%d", len(args)))
		}
		var d1, d2, other int
		if err := tx.QueryRowContext(ctx, `SELECT count(CASE WHEN division = 1 AND NOT is_qualifier THEN 1 END),
			count(CASE WHEN division = 2 AND NOT is_qualifier THEN 1 END),
			count(CASE WHEN division NOT IN (1, 2) OR (is_qualifier AND team_id NOT IN (`+strings.Join(in, ", ")+`)) THEN 1 END)
			FROM season_teams WHERE season_id = ?1`, args...).Scan(&d1, &d2, &other); err != nil {
			return err
		}
		if d1 != teamsPerDivision || d2 != teamsPerDivision || other != 0 {
			return fmt.Errorf("%w: target holds %d/%d teams and %d others", ErrTransitionConflicts, d1, d2, other)
		}
		// The relegation entries are history now: none is removed any more.
		if _, err := tx.ExecContext(ctx, "DELETE FROM transition_fixture_entries WHERE season_id = ?", t.To.ID); err != nil {
			return err
		}
		result, err := json.Marshal(res)
		if err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, `UPDATE league_transitions SET published_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
			published_by = ?, result = ? WHERE id = ? AND published_at IS NULL`, by, string(result), id)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil || n != 1 {
			if err == nil {
				err = ErrTransitionPublished
			}
			return err
		}
		return audit(ctx, tx, by, "transition.publish", t.target(), map[string]any{
			"kind": string(t.Kind), "division1": res.Division1, "division2": res.Division2, "out": res.Out,
			"entered": out.Entered, "kept": out.Kept, "reactivated": reactivated,
		})
	})
	return out, err
}

// TransitionCandidates are the teams that can be ranked in the qualifier of
// a transition out of from: every team not in from's divisions, by name.
func (s *Store) TransitionCandidates(ctx context.Context, from int64) ([]TransitionTeam, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, slug, name FROM teams WHERE id NOT IN (
		SELECT team_id FROM season_teams WHERE season_id = ? AND NOT is_qualifier) ORDER BY name, slug`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TransitionTeam{}
	for rows.Next() {
		var t TransitionTeam
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

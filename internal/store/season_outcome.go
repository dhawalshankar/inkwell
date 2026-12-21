package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"inkwell/internal/league"
)

// The hand-offs at the end of a season (/admin/playoffs): the qualifier
// tournament's winner becomes the season's qualifier team, and the final
// table with the relegation results says where every team plays next
// season, which ApplyOutcome enters there.

var (
	ErrQualifierEntered  = errors.New("a qualifier team is entered already")
	ErrNoQualifierWinner = errors.New("no finished qualifier tournament for this season")
	// The winner already plays the season as a league team.
	ErrQualifierInLeague = errors.New("the qualifier winner plays in the league this season")
	ErrOutcomeOpen       = errors.New("the season's outcome isn't decided yet")
	ErrOutcomeSeason     = errors.New("the outcome goes to another season")
)

// QualifierWinner is the winner of the season's finished qualifier
// tournament (the latest, if there are several).
type QualifierWinner struct {
	TeamID     int64
	Team       league.Team
	Tournament string
}

func qualifierWinner(ctx context.Context, q querier, seasonID int64) (*QualifierWinner, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM tournaments WHERE season_id = ? AND status = 'complete'
		ORDER BY coalesce(finished_at, '') DESC, id DESC LIMIT 1`, seasonID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st, err := tournamentState(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if len(st.Standings) == 0 {
		return nil, nil
	}
	p := st.Participant(st.Standings[0].ID)
	if p == nil {
		return nil, nil
	}
	w := &QualifierWinner{TeamID: p.Team.ID, Team: league.Team{Slug: p.Team.Slug, Name: p.Team.Name, HasLogo: p.LogoPath != nil},
		Tournament: st.Name}
	return w, nil
}

// EnterQualifierWinner enters the winner of the season's qualifier tournament
// as its qualifier team, in the lowest division, so the qualifier relegation
// can be made.
func (s *Store) EnterQualifierWinner(ctx context.Context, se Season, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if err := lockedByTransition(ctx, tx, se.ID); err != nil {
			return err
		}
		qualifiers, err := qualifierTeams(ctx, tx, se.ID)
		if err != nil {
			return err
		}
		if len(qualifiers) > 0 {
			return ErrQualifierEntered
		}
		w, err := qualifierWinner(ctx, tx, se.ID)
		if err != nil {
			return err
		}
		if w == nil {
			return ErrNoQualifierWinner
		}
		var entered bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM season_teams WHERE season_id = ? AND team_id = ?)",
			se.ID, w.TeamID).Scan(&entered); err != nil {
			return err
		}
		if entered {
			return ErrQualifierInLeague
		}
		var lowest int
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(division), 2) FROM season_teams WHERE season_id = ? AND NOT is_qualifier",
			se.ID).Scan(&lowest); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO season_teams (season_id, team_id, division, is_qualifier, edited_at)
			VALUES (?, ?, ?, 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`, se.ID, w.TeamID, lowest); err != nil {
			return err
		}
		if err := checkEntryManagers(ctx, tx, se.ID, w.TeamID, w.Team.Name, time.Now()); err != nil {
			return err
		}
		e := TeamEntry{Division: lowest, IsQualifier: true}
		detail := auditEntry(e)
		detail["tournament"] = w.Tournament
		return audit(ctx, tx, by, "team.entry.create", entryTarget(w.Team.Name, se.Name), detail)
	})
}

// Why a season's outcome isn't decided yet.
const (
	OutcomeTable     = "table"     // regular matches without a published result
	OutcomeDiv1      = "div1"      // Division 1's relegation isn't played and published
	OutcomeQualifier = "qualifier" // the qualifier relegation isn't played and published
	// A relegation match doesn't pair the teams the final table puts there.
	OutcomeMismatch = "mismatch"
)

// OutcomeTeam is a team and where it plays next season.
type OutcomeTeam struct {
	ID   int64
	Team league.Team
	// Its division this season; 0 for the qualifier team.
	From int
}

// SeasonOutcome is where the teams of a season play next season: Division
// 1 and 2, and the ones leaving the league. Open lists what is still
// missing; the lists are filled only once it is empty.
type SeasonOutcome struct {
	Open       []string
	Div1, Div2 []OutcomeTeam
	Out        []OutcomeTeam
	// No qualifier team was entered, so Division 2's qualifier spot stays.
	NoQualifier bool
}

func (o SeasonOutcome) Decided() bool { return len(o.Open) == 0 }

func seasonTeamIDs(ctx context.Context, q querier, seasonID int64) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.slug, t.id FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ?`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var slug string
		var id int64
		if err := rows.Scan(&slug, &id); err != nil {
			return nil, err
		}
		out[slug] = id
	}
	return out, rows.Err()
}

// seasonOutcome follows the season's relegation model (Regelwerk §2.4): the
// direct moves by table position, then each relegation match's winner takes
// the upper division. It needs Division 1 and 2.
func (s *Store) seasonOutcome(ctx context.Context, q querier, se Season) (SeasonOutcome, error) {
	var out SeasonOutcome
	ps, err := s.postseasonAdmin(ctx, q, se)
	if err != nil {
		return out, err
	}
	rel := ps.Relegation
	if !rel.Available {
		return out, ErrNoRelegation
	}
	if !rel.Complete() {
		out.Open = append(out.Open, OutcomeTable)
	}
	plan := rel.Plan
	decided := func(k *KnockoutAdmin) bool { return k != nil && k.Final() && k.Winner() != "" }
	if plan.RelegationUpper != nil && plan.RelegationLower != nil {
		switch k := rel.Div1; {
		case !decided(k):
			out.Open = append(out.Open, OutcomeDiv1)
		case k.TeamA.Slug != plan.RelegationUpper.Team.Slug || k.TeamB.Slug != plan.RelegationLower.Team.Slug:
			out.Open = append(out.Open, OutcomeMismatch)
		}
	}
	if plan.QualifierRelegation != nil {
		switch k := rel.Qualifier; {
		case k == nil && len(rel.Qualifiers) == 0:
			out.NoQualifier = true
		case !decided(k):
			out.Open = append(out.Open, OutcomeQualifier)
		case k.TeamA.Slug != plan.QualifierRelegation.Team.Slug:
			out.Open = append(out.Open, OutcomeMismatch)
		}
	}
	out.Open = slices.Compact(out.Open)
	if !out.Decided() {
		return out, nil
	}

	ids, err := seasonTeamIDs(ctx, q, se.ID)
	if err != nil {
		return out, err
	}
	tables, err := s.Standings(ctx, se.ID)
	if err != nil {
		return out, err
	}
	next := map[string]int{} // slug -> next season's division, 0 for out
	from := map[string]OutcomeTeam{}
	for _, t := range tables {
		for _, r := range t.Rows {
			from[r.Team.Slug] = OutcomeTeam{ID: ids[r.Team.Slug], Team: r.Team, From: t.Division}
			if t.Division <= 2 {
				next[r.Team.Slug] = t.Division
			}
		}
	}
	for _, r := range plan.Down {
		next[r.Team.Slug] = 2
	}
	for _, r := range plan.Up {
		next[r.Team.Slug] = 1
	}
	for _, r := range plan.Out {
		next[r.Team.Slug] = 0
	}
	if k := rel.Div1; k != nil && plan.RelegationUpper != nil {
		winner, loser := k.winnerTeam(), k.loser()
		next[winner.Slug], next[loser.Slug] = 1, 2
	}
	if k := rel.Qualifier; k != nil && plan.QualifierRelegation != nil {
		winner, loser := k.winnerTeam(), k.loser()
		if _, ok := from[k.TeamB.Slug]; !ok {
			from[k.TeamB.Slug] = OutcomeTeam{ID: ids[k.TeamB.Slug], Team: k.TeamB}
		}
		next[winner.Slug], next[loser.Slug] = 2, 0
	}
	// Table order within each list: this season's division, then its table.
	order := []string{}
	for _, t := range tables {
		for _, r := range t.Rows {
			order = append(order, r.Team.Slug)
		}
	}
	for slug := range from {
		if !slices.Contains(order, slug) {
			order = append(order, slug)
		}
	}
	for _, slug := range order {
		d, ok := next[slug]
		if !ok {
			continue
		}
		switch t := from[slug]; d {
		case 1:
			out.Div1 = append(out.Div1, t)
		case 2:
			out.Div2 = append(out.Div2, t)
		default:
			out.Out = append(out.Out, t)
		}
	}
	return out, nil
}

func (s *Store) SeasonOutcome(ctx context.Context, se Season) (SeasonOutcome, error) {
	return s.seasonOutcome(ctx, s.db, se)
}

// OutcomeApplied is what ApplyOutcome did in the target season: teams
// entered, entries whose division changed, entries already right, and teams
// whose entry it left alone because they have matches there in another
// division or leave the league but are entered.
type OutcomeApplied struct {
	Entered, Moved, Kept int
	Conflicts            []string
}

// ApplyOutcome enters every team of se's outcome in the season to: the ones
// not entered there yet in their division, and entered ones moved to it while
// they have no matches there. A qualifier team that won its way in becomes an
// active league team. Teams leaving the league aren't touched.
func (s *Store) ApplyOutcome(ctx context.Context, se Season, to int64, by *int64) (OutcomeApplied, error) {
	var out OutcomeApplied
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if to == se.ID {
			return ErrOutcomeSeason
		}
		target, err := seasonName(ctx, tx, to)
		if err != nil {
			return err
		}
		if err := lockedByTransition(ctx, tx, to); err != nil {
			return err
		}
		o, err := s.seasonOutcome(ctx, tx, se)
		if err != nil {
			return err
		}
		if !o.Decided() {
			return ErrOutcomeOpen
		}
		for _, list := range []struct {
			division int
			teams    []OutcomeTeam
		}{{1, o.Div1}, {2, o.Div2}} {
			for _, t := range list.teams {
				admin, err := teamAdmin(ctx, tx, t.ID, to)
				if err != nil {
					return err
				}
				e := TeamEntry{Division: list.division}
				switch {
				case admin.Entry == nil:
					if _, err := tx.ExecContext(ctx, `INSERT INTO season_teams (season_id, team_id, division, is_qualifier, edited_at)
						VALUES (?, ?, ?, 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))`, to, t.ID, e.Division); err != nil {
						return err
					}
					if err := checkEntryManagers(ctx, tx, to, t.ID, t.Team.Name, time.Now()); err != nil {
						return err
					}
					out.Entered++
				case *admin.Entry == e:
					out.Kept++
					continue
				case admin.Matches > 0:
					out.Conflicts = append(out.Conflicts, t.Team.Name)
					continue
				default:
					if _, err := tx.ExecContext(ctx, `UPDATE season_teams SET division = ?, is_qualifier = 0,
						edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE season_id = ? AND team_id = ?`, e.Division, to, t.ID); err != nil {
						return err
					}
					out.Moved++
				}
				if !admin.Active {
					if _, err := tx.ExecContext(ctx, "UPDATE teams SET active = 1 WHERE id = ?", t.ID); err != nil {
						return err
					}
				}
			}
		}
		for _, t := range o.Out {
			admin, err := teamAdmin(ctx, tx, t.ID, to)
			if err != nil {
				return err
			}
			if admin.Entry != nil && !admin.Entry.IsQualifier {
				out.Conflicts = append(out.Conflicts, t.Team.Name)
			}
		}
		if out.Entered+out.Moved == 0 {
			return nil
		}
		return audit(ctx, tx, by, "season.outcome", se.Name+" → "+target, map[string]any{
			"entered": out.Entered, "moved": out.Moved, "kept": out.Kept, "conflicts": len(out.Conflicts),
		})
	})
	return out, err
}

// QualifierWinner is the winner of the season's latest finished qualifier
// tournament, or nil.
func (s *Store) QualifierWinner(ctx context.Context, seasonID int64) (*QualifierWinner, error) {
	return qualifierWinner(ctx, s.db, seasonID)
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"inkwell/internal/roster"
)

// The league officials' view of every dach2027 roster: teams to review,
// stints awaiting an eligibility ruling and the season's additions and
// transfers. It only reads; changes go through JoinDACHRoster,
// RuleDACHEffective, CorrectDACHStart and VoidDACHAddition.

type DACHTeamReview struct {
	Team     MatchTeam
	Division int
	Roster   DACHRoster
	// Active players allowed to play in the overview's NextSlot.
	Eligible int
	// The latest departure from the roster, if any.
	LastDeparture *string
}

type DACHPendingRuling struct {
	Team   MatchTeam
	Member DACHMember
}

// DACHChange is an addition or a transfer of the season.
type DACHChange struct {
	MembershipID int64
	Kind         roster.Kind
	Player       MatchTeam
	// From is empty for an addition.
	From, To  MatchTeam
	JoinedAt  string
	Effective *int
	// The first slot its registration day allows.
	Earliest int
	Ruling   *string
	LeftAt   *string
	// Name or email of the account that entered it; nil for the system or a
	// deleted account.
	By *string
	// Set once it was voided as a mistake.
	VoidedAt, VoidReason *string
}

type DACHRosterOverview struct {
	// The fixture slot coming up on the overview's day: the matchday whose
	// window holds it or starts next, or the finals after the last one.
	NextSlot     int
	LastMatchday int
	Teams        []DACHTeamReview
	Pending      []DACHPendingRuling
	Changes      []DACHChange
}

// nextSlot is the first fixture slot whose window hasn't ended by day.
func nextSlot(windows []roster.Window, day string) int {
	last := 0
	for _, w := range windows {
		last = max(last, w.No)
		if w.To == "" || day <= w.To {
			return w.No
		}
	}
	return roster.AfterRegular(last)
}

func (s *Store) DACHRosterOverview(ctx context.Context, seasonID int64, now time.Time) (DACHRosterOverview, error) {
	out := DACHRosterOverview{Teams: []DACHTeamReview{}, Pending: []DACHPendingRuling{}, Changes: []DACHChange{}}
	if err := dachSeason(ctx, s.db, seasonID); err != nil {
		return out, err
	}
	windows, err := seasonWindows(ctx, s.db, seasonID)
	if err != nil {
		return out, err
	}
	out.NextSlot = nextSlot(windows, now.In(scheduleZone).Format(time.DateOnly))
	if len(windows) > 0 {
		out.LastMatchday = windows[len(windows)-1].No
	}
	teams, err := s.dachSeasonTeams(ctx, seasonID)
	if err != nil {
		return out, err
	}
	for _, team := range teams {
		ro, err := s.DACHRoster(ctx, seasonID, team.ID)
		if err != nil {
			return out, err
		}
		review := DACHTeamReview{Team: team, Division: ro.Division, Roster: ro}
		for _, m := range ro.Active {
			if m.Effective == nil {
				out.Pending = append(out.Pending, DACHPendingRuling{team, m})
			} else if m.Attested && *m.Effective <= out.NextSlot {
				review.Eligible++
			}
		}
		for _, m := range ro.Former {
			if m.Voided {
				continue
			}
			if review.LastDeparture == nil || *m.LeftAt > *review.LastDeparture {
				review.LastDeparture = m.LeftAt
			}
		}
		out.Teams = append(out.Teams, review)
	}
	if out.Changes, err = s.dachChanges(ctx, seasonID, windows); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) dachSeasonTeams(ctx context.Context, seasonID int64) ([]MatchTeam, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.slug, t.name FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = ? ORDER BY st.is_qualifier, st.division, lower(t.name)`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchTeam{}
	for rows.Next() {
		var t MatchTeam
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) dachChanges(ctx context.Context, seasonID int64, windows []roster.Window) ([]DACHChange, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.kind, p.id, p.slug, p.name, ft.id, ft.slug, ft.name, tt.id, tt.slug, tt.name,
		       m.joined_at, m.effective_matchday, m.ruling, m.left_at, nullif(coalesce(nullif(a.name, ''), a.email), ''), m.voided_at, m.void_reason
		FROM roster_memberships m
		JOIN players p ON p.id = m.player_id
		JOIN teams tt ON tt.id = m.team_id
		LEFT JOIN roster_memberships f ON f.id = m.transfer_from
		LEFT JOIN teams ft ON ft.id = f.team_id
		LEFT JOIN accounts a ON a.id = m.created_by
		WHERE m.season_id = ? AND m.kind IN ('addition', 'transfer')
		ORDER BY m.joined_at DESC, m.id DESC`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DACHChange{}
	for rows.Next() {
		var c DACHChange
		var fromID sql.NullInt64
		var fromSlug, fromName sql.NullString
		if err := rows.Scan(&c.MembershipID, &c.Kind, &c.Player.ID, &c.Player.Slug, &c.Player.Name, &fromID, &fromSlug, &fromName,
			&c.To.ID, &c.To.Slug, &c.To.Name, &c.JoinedAt, &c.Effective, &c.Ruling, &c.LeftAt, &c.By, &c.VoidedAt, &c.VoidReason); err != nil {
			return nil, err
		}
		c.From = MatchTeam{fromID.Int64, fromSlug.String, fromName.String}
		if c.Earliest, err = earliestSlot(windows, c.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DACHTransferCandidate is a player who was on a roster of the season, with
// the team they are on now or else the one they last left.
type DACHTransferCandidate struct {
	ID         int64
	Slug, Name string
	Nickname   *string
	Attested   bool
	Team       MatchTeam
	Division   int
	Active     bool
	// Every stint they had this season was voided, so this is no transfer.
	Voided bool
}

const transferCandidateQuery = `
	SELECT p.id, p.slug, p.name, p.nickname,
	       EXISTS (SELECT 1 FROM player_attestations a WHERE a.player_id = p.id AND a.kind = 'min_age_13'),
	       t.id, t.slug, t.name, CASE WHEN st.is_qualifier THEN 0 ELSE st.division END, m.left_at IS NULL, m.voided_at IS NOT NULL
	FROM roster_memberships m
	JOIN players p ON p.id = m.player_id
	JOIN teams t ON t.id = m.team_id
	JOIN season_teams st ON st.season_id = m.season_id AND st.team_id = m.team_id
	WHERE m.season_id = ?1 AND p.erased_at IS NULL AND (?2 IS NULL OR p.id = ?2)
	  AND m.id = (SELECT m2.id FROM roster_memberships m2 WHERE m2.season_id = ?1 AND m2.player_id = p.id
	              ORDER BY m2.voided_at IS NULL DESC, m2.left_at IS NULL DESC, m2.left_at DESC, m2.id DESC LIMIT 1)
	ORDER BY lower(p.name), p.slug`

func scanTransferCandidate(row interface{ Scan(...any) error }) (DACHTransferCandidate, error) {
	var c DACHTransferCandidate
	err := row.Scan(&c.ID, &c.Slug, &c.Name, &c.Nickname, &c.Attested, &c.Team.ID, &c.Team.Slug, &c.Team.Name, &c.Division, &c.Active, &c.Voided)
	return c, err
}

// DACHTransferCandidates are players with q in their folded name or nickname
// who have a stint on a roster of the season: only they can transfer (§9),
// unless it was voided.
func (s *Store) DACHTransferCandidates(ctx context.Context, seasonID int64, q string) ([]DACHTransferCandidate, error) {
	needle := slugFold(q)
	out := []DACHTransferCandidate{}
	if needle == "" {
		return out, nil
	}
	if err := dachSeason(ctx, s.db, seasonID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, transferCandidateQuery, seasonID, nil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() && len(out) < maxCandidates {
		c, err := scanTransferCandidate(rows)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(slugFold(c.Name), needle) && (c.Nickname == nil || !strings.Contains(slugFold(*c.Nickname), needle)) {
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DACHLatestStint is the player's current stint in the season, or else the
// one they left last, a voided one only if there is no other; ErrNoRoster if
// they have none.
func (s *Store) DACHLatestStint(ctx context.Context, seasonID, playerID int64) (DACHTransferCandidate, error) {
	if err := dachSeason(ctx, s.db, seasonID); err != nil {
		return DACHTransferCandidate{}, err
	}
	c, err := scanTransferCandidate(s.db.QueryRowContext(ctx, transferCandidateQuery, seasonID, playerID))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoRoster
	}
	return c, err
}

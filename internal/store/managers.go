package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/roster"
)

var (
	ErrAlreadyManager  = errors.New("account already manages this team")
	ErrAccountDisabled = errors.New("account is disabled")
	ErrNotManager      = errors.New("account doesn't manage this team")
	ErrNotManualStep   = errors.New("onboarding step isn't ticked by hand")
)

// OnboardingSteps in the order a manager sees them; ManualSteps are ticked by
// hand, the others follow from the team's data.
var (
	OnboardingSteps = []string{"profile", "logo", "roster", "rules", "discord"}
	// Ticks are kept per team, not per season: having read the rules up to
	// Season 3 says nothing about the 2027 ones, so those have their own step.
	DACHOnboardingSteps = []string{"profile", "logo", "country", "dach_roster", "helpers", "dach_rules", "discord"}
	ManualSteps         = []string{"rules", "discord", "helpers", "dach_rules"}
)

type Manager struct {
	AccountID int64
	Email     string
	Name      string
	// The account has a password, i.e. its invite was used.
	Active  bool
	AddedAt string
}

const managerQuery = `
	SELECT a.id, a.email, a.name, a.password_hash IS NOT NULL, tm.added_at
	FROM team_managers tm JOIN accounts a ON a.id = tm.account_id`

func scanManager(row interface{ Scan(...any) error }) (Manager, error) {
	var m Manager
	err := row.Scan(&m.AccountID, &m.Email, &m.Name, &m.Active, &m.AddedAt)
	return m, err
}

// AddManager links the account with email to the team as its manager, giving
// it the manager role. An email without an account, or one whose invite isn't
// used yet, gets a new invite, whose token it returns; an active account gets
// none (""). An account already linked that lost the role gets it back.
func (s *Store) AddManager(ctx context.Context, teamID int64, email string, by *int64, now time.Time) (Manager, string, error) {
	var m Manager
	var token string
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var err error
		m, token, err = addManager(ctx, tx, teamID, email, by, now)
		return err
	})
	return m, token, err
}

func addManager(ctx context.Context, tx *sql.Tx, teamID int64, email string, by *int64, now time.Time) (Manager, string, error) {
	email = NormalizeEmail(email)
	if !strings.Contains(email, "@") {
		return Manager{}, "", ErrBadEmail
	}
	team, err := teamAdmin(ctx, tx, teamID, 0)
	if err != nil {
		return Manager{}, "", err
	}
	a, err := scanAccount(ctx, tx, "email = ?", email)
	var id int64
	var linked bool
	switch {
	case errors.Is(err, ErrNoAccount):
	case err != nil:
		return Manager{}, "", err
	case a.Disabled:
		return Manager{}, "", ErrAccountDisabled
	default:
		id = a.ID
		if linked, err = managesTeam(ctx, tx, id, teamID); err != nil {
			return Manager{}, "", err
		}
		if linked && a.HasRole("manager") {
			return Manager{}, "", ErrAlreadyManager
		}
		if err := dachManagerConflict(ctx, tx, teamID, id, now); err != nil {
			return Manager{}, "", err
		}
	}
	id, token, err := grantRole(ctx, tx, a, email, "manager", by, now)
	if err != nil {
		return Manager{}, "", err
	}
	if !linked {
		if _, err := tx.ExecContext(ctx, "INSERT INTO team_managers (team_id, account_id, added_at, added_by) VALUES (?, ?, ?, ?)",
			teamID, id, stamp(now), by); err != nil {
			return Manager{}, "", err
		}
	}
	m, err := scanManager(tx.QueryRowContext(ctx, managerQuery+" WHERE tm.team_id = ? AND tm.account_id = ?", teamID, id))
	if err != nil || linked {
		return m, token, err
	}
	return m, token, audit(ctx, tx, by, "manager.add", team.Name, map[string]any{"account": id})
}

// RemoveManager unlinks a manager from the team. An active account, or one that
// still manages another team, keeps its role. A pending account that manages no
// team any more loses the manager role, and its invite too unless another role
// still needs it.
func (s *Store) RemoveManager(ctx context.Context, teamID, accountID int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		team, err := teamAdmin(ctx, tx, teamID, 0)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM team_managers WHERE team_id = ? AND account_id = ?", teamID, accountID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotManager
		}
		if err := audit(ctx, tx, by, "manager.remove", team.Name, map[string]any{"account": accountID}); err != nil {
			return err
		}
		return dropUnusedManagerInvite(ctx, tx, accountID, by)
	})
}

func dropUnusedManagerInvite(ctx context.Context, tx *sql.Tx, accountID int64, by *int64) error {
	var managesOther bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM team_managers WHERE account_id = ?)", accountID).Scan(&managesOther); err != nil {
		return err
	}
	return dropUnusedRole(ctx, tx, accountID, "manager", managesOther, by)
}

// grantRole gives the account a (nil: none with email yet) role: an account
// without a password gets a new invite, whose token it returns; an active one
// gets the role at once and no token. It returns the account's id.
func grantRole(ctx context.Context, tx *sql.Tx, a *Account, email, role string, by *int64, now time.Time) (int64, string, error) {
	if a == nil || a.PasswordHash == "" {
		return invite(ctx, tx, email, []string{role}, by, now)
	}
	if a.HasRole(role) {
		return a.ID, "", nil
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO account_roles (account_id, role) VALUES (?, ?)", a.ID, role); err != nil {
		return 0, "", err
	}
	to := append(slices.Clone(a.Roles), role)
	slices.Sort(to)
	return a.ID, "", audit(ctx, tx, by, "account.roles", a.Email, map[string]any{"from": a.Roles, "to": to})
}

// dropUnusedRole takes role back from a pending account that no longer needs
// it (inUse false), and its invite too unless another role still needs it.
func dropUnusedRole(ctx context.Context, tx *sql.Tx, accountID int64, role string, inUse bool, by *int64) error {
	a, err := scanAccount(ctx, tx, "id = ?", accountID)
	if err != nil {
		return err
	}
	if a.PasswordHash != "" || inUse || !a.HasRole(role) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM account_roles WHERE account_id = ? AND role = ?", accountID, role); err != nil {
		return err
	}
	to := slices.DeleteFunc(slices.Clone(a.Roles), func(r string) bool { return r == role })
	if err := audit(ctx, tx, by, "account.roles", a.Email, map[string]any{"from": a.Roles, "to": to}); err != nil {
		return err
	}
	if len(to) > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM tokens WHERE account_id = ? AND kind = ? AND used_at IS NULL", accountID, TokenInvite); err != nil {
		return err
	}
	return audit(ctx, tx, by, "account.invite_revoke", a.Email, nil)
}

// Managers lists the team's managers in the order they were added.
func (s *Store) Managers(ctx context.Context, teamID int64) ([]Manager, error) {
	rows, err := s.db.QueryContext(ctx, managerQuery+" WHERE tm.team_id = ? ORDER BY tm.added_at, a.id", teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Manager{}
	for rows.Next() {
		m, err := scanManager(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type ManagedTeam struct {
	ID       int64
	Slug     string
	Name     string
	LogoPath *string
}

func (s *Store) managedTeams(ctx context.Context, where string, args ...any) ([]ManagedTeam, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT t.id, t.slug, t.name, t.logo_path FROM teams t WHERE "+where+" ORDER BY lower(t.name), t.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ManagedTeam{}
	for rows.Next() {
		var t ManagedTeam
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name, &t.LogoPath); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ManagedTeams(ctx context.Context, accountID int64) ([]ManagedTeam, error) {
	return s.managedTeams(ctx, "t.id IN (SELECT team_id FROM team_managers WHERE account_id = ?)", accountID)
}

// ManageableTeams are the teams an admin can open in /manager: the active
// ones and those playing a tournament that hasn't finished.
func (s *Store) ManageableTeams(ctx context.Context) ([]ManagedTeam, error) {
	return s.managedTeams(ctx, `t.active OR t.id IN (SELECT p.team_id FROM participants p
		JOIN tournaments tn ON tn.id = p.tournament_id WHERE tn.status <> 'complete')`)
}

func managesTeam(ctx context.Context, q querier, accountID, teamID int64) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM team_managers WHERE account_id = ? AND team_id = ?)",
		accountID, teamID).Scan(&ok)
	return ok, err
}

func (s *Store) ManagesTeam(ctx context.Context, accountID, teamID int64) (bool, error) {
	return managesTeam(ctx, s.db, accountID, teamID)
}

func (s *Store) TeamID(ctx context.Context, slug string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM teams WHERE slug = ?", slug).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoTeam
	}
	return id, err
}

func (s *Store) SetOnboardingStep(ctx context.Context, teamID int64, step string, done bool, by *int64, now time.Time) error {
	if !slices.Contains(ManualSteps, step) {
		return ErrNotManualStep
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		team, err := teamAdmin(ctx, tx, teamID, 0)
		if err != nil {
			return err
		}
		var res sql.Result
		if done {
			res, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO onboarding_steps (team_id, step, done_at, done_by) VALUES (?, ?, ?, ?)",
				teamID, step, stamp(now), by)
		} else {
			res, err = tx.ExecContext(ctx, "DELETE FROM onboarding_steps WHERE team_id = ? AND step = ?", teamID, step)
		}
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return audit(ctx, tx, by, "manager.onboarding", team.Name, map[string]any{"step": step, "done": done})
	})
}

func auditProfile(t TeamSettings) map[string]any {
	return map[string]any{"founded": text(t.Founded), "discord": text(t.Discord), "homepage": text(t.Homepage),
		"instagram": text(t.Instagram), "twitch": text(t.Twitch), "youtube": text(t.YouTube), "twitterX": text(t.TwitterX)}
}

// UpdateTeamProfile sets the parts of a team its managers change; nil clears one.
func (s *Store) UpdateTeamProfile(ctx context.Context, teamID int64, discord, founded *string, links TeamLinks, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := teamAdmin(ctx, tx, teamID, 0)
		if err != nil {
			return err
		}
		next := old.TeamSettings
		next.Discord, next.Founded, next.TeamLinks = discord, founded, links
		diff := changed(auditProfile(old.TeamSettings), auditProfile(next))
		if len(diff["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE teams SET discord = ?, founded = ?, homepage = ?, instagram = ?, twitch = ?,
			youtube = ?, twitter_x = ?, edited_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
			discord, founded, links.Homepage, links.Instagram, links.Twitch, links.YouTube, links.TwitterX, teamID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "manager.profile", old.Name, diff)
	})
}

type ManagerRosterEntry struct {
	Slug, Name, Role string
}

type OnboardingStep struct {
	Step   string
	Done   bool
	Manual bool
	DoneAt *string
}

// ManagerDashboard is what a team's managers see, for the current season.
type ManagerDashboard struct {
	Team       TeamAdmin
	Season     *Season
	Division   *int
	Roster     []ManagerRosterEntry
	Matches    []MatchSummary
	Onboarding []OnboardingStep
}

func (s *Store) ManagerDashboard(ctx context.Context, teamID int64) (*ManagerDashboard, error) {
	season, ok, err := s.CurrentSeason(ctx)
	if err != nil {
		return nil, err
	}
	d := &ManagerDashboard{Roster: []ManagerRosterEntry{}, Matches: []MatchSummary{}}
	var seasonID int64
	if ok {
		d.Season, seasonID = &season, season.ID
	}
	if d.Team, err = teamAdmin(ctx, s.db, teamID, seasonID); err != nil {
		return nil, err
	}
	if d.Team.Entry != nil {
		d.Division = &d.Team.Entry.Division
	}
	if err := s.dashboardRoster(ctx, d, teamID, seasonID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, matchSummaryQuery+`
		WHERE m.season_id = ?1 AND ?2 IN (m.team_a, m.team_b)
		GROUP BY m.id
		ORDER BY m.scheduled_at IS NULL, m.scheduled_at, m.id`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMatchSummary(rows)
		if err != nil {
			return nil, err
		}
		d.Matches = append(d.Matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ticked := map[string]string{}
	steps, err := s.db.QueryContext(ctx, "SELECT step, done_at FROM onboarding_steps WHERE team_id = ?", teamID)
	if err != nil {
		return nil, err
	}
	defer steps.Close()
	for steps.Next() {
		var step, at string
		if err := steps.Scan(&step, &at); err != nil {
			return nil, err
		}
		ticked[step] = at
	}
	if err := steps.Err(); err != nil {
		return nil, err
	}
	var format league.CompetitionFormat
	if ok {
		if format, err = seasonCompetitionFormat(ctx, s.db, seasonID); err != nil {
			return nil, err
		}
	}
	t := d.Team
	computed := map[string]bool{
		"profile": filled(t.Discord) && filled(t.Founded),
		"logo":    t.LogoPath != nil,
		"roster":  len(d.Roster) >= MinRoster,
	}
	list := OnboardingSteps
	if format == league.FormatDACH2027 {
		list = DACHOnboardingSteps
		if computed["country"], computed["dach_roster"], err = s.dachReadiness(ctx, seasonID, teamID); err != nil {
			return nil, err
		}
	}
	for _, step := range list {
		st := OnboardingStep{Step: step, Manual: slices.Contains(ManualSteps, step)}
		if st.Manual {
			if at, ok := ticked[step]; ok {
				st.Done, st.DoneAt = true, &at
			}
		} else {
			st.Done = computed[step]
		}
		d.Onboarding = append(d.Onboarding, st)
	}
	return d, nil
}

// dachReadiness says whether the team's country is set, and whether its roster
// has 6 to 12 players who all have the 13+ attestation.
func (s *Store) dachReadiness(ctx context.Context, seasonID, teamID int64) (country, rosterReady bool, err error) {
	team, err := dachTeamEntry(ctx, s.db, seasonID, teamID)
	if errors.Is(err, ErrTeamNotEntered) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	var players, attested int
	err = s.db.QueryRowContext(ctx, `
		SELECT count(*), count(a.player_id)
		FROM roster_memberships rm LEFT JOIN player_attestations a ON a.player_id = rm.player_id AND a.kind = 'min_age_13'
		WHERE rm.season_id = ? AND rm.team_id = ? AND rm.left_at IS NULL`, seasonID, teamID).Scan(&players, &attested)
	rules := roster.DACH2027
	return team.country != nil, players >= rules.MinPlayers && players <= rules.MaxPlayers && attested == players, err
}

func filled(p *string) bool { return p != nil && strings.TrimSpace(*p) != "" }

func (s *Store) dashboardRoster(ctx context.Context, d *ManagerDashboard, teamID, seasonID int64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT p.slug, p.name, r.role FROM `+seasonRosters+` r JOIN players p ON p.id = r.player_id
		WHERE r.season_id = ? AND r.team_id = ? AND p.erased_at IS NULL
		ORDER BY CASE r.role WHEN 'captain' THEN 0 WHEN 'player' THEN 1 ELSE 2 END, lower(p.name)`, seasonID, teamID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e ManagerRosterEntry
		if err := rows.Scan(&e.Slug, &e.Name, &e.Role); err != nil {
			return err
		}
		d.Roster = append(d.Roster, e)
	}
	return rows.Err()
}

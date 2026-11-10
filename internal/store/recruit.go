package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/auth"
)

// Recruit links (/r#token): admins hand them out to find judges and
// streamers. Following one, a candidate applies; a judge candidate gets the
// judge test with it. The admin then invites the applicant, which makes an
// account with the role, or declines.

var (
	ErrNoRecruitLink        = errors.New("recruit link is unknown, used up, revoked or expired")
	ErrNoRecruitApplication = errors.New("no such application")
	ErrApplicationHandled   = errors.New("application already handled")
)

var RecruitKinds = []string{"judge", "streamer"}

const (
	// Applications are deleted this long after the admin handled them, and
	// open ones this long after they came in.
	RecruitHandledDays = 90
	RecruitOpenDays    = 180
	// The judge test a judge candidate gets with the application.
	RecruitTestDays        = 14
	RecruitTestPassPercent = 80
)

type RecruitLink struct {
	ID        int64
	Kind      string
	Label     string
	MaxUses   *int
	Uses      int
	CreatedAt string
	ExpiresAt string
	RevokedAt *string
}

// Usable is whether the link still takes applications at now.
func (l RecruitLink) Usable(now time.Time) bool {
	return l.RevokedAt == nil && l.ExpiresAt > stamp(now) && (l.MaxUses == nil || l.Uses < *l.MaxUses)
}

const recruitLinkQuery = "SELECT id, kind, label, max_uses, uses, created_at, expires_at, revoked_at FROM recruit_links"

func scanRecruitLinks(ctx context.Context, q querier, where string, args ...any) ([]RecruitLink, error) {
	rows, err := q.QueryContext(ctx, recruitLinkQuery+" "+where+" ORDER BY created_at DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecruitLink{}
	for rows.Next() {
		var l RecruitLink
		if err := rows.Scan(&l.ID, &l.Kind, &l.Label, &l.MaxUses, &l.Uses, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) RecruitLinks(ctx context.Context) ([]RecruitLink, error) {
	return scanRecruitLinks(ctx, s.db, "")
}

func recruitTarget(l RecruitLink) string { return "Rekrutierungslink " + l.Label }

// CreateRecruitLink returns the link with its token, which isn't stored.
func (s *Store) CreateRecruitLink(ctx context.Context, kind, label string, maxUses *int, expires time.Time, by *int64, now time.Time) (RecruitLink, string, error) {
	token, hash := auth.NewToken()
	l := RecruitLink{Kind: kind, Label: label, MaxUses: maxUses, CreatedAt: stamp(now), ExpiresAt: stamp(expires)}
	if !slices.Contains(RecruitKinds, kind) {
		return l, "", ErrUnknownRole
	}
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO recruit_links (token_hash, kind, label, max_uses, created_at, created_by, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, hash, kind, label, maxUses, l.CreatedAt, by, l.ExpiresAt).Scan(&l.ID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "recruit.link_create", recruitTarget(l), map[string]any{"kind": kind, "maxUses": deref(maxUses), "expiresAt": l.ExpiresAt})
	})
	return l, token, err
}

func (s *Store) RevokeRecruitLink(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		list, err := scanRecruitLinks(ctx, tx, "WHERE id = ?", id)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return ErrNoRecruitLink
		}
		if list[0].RevokedAt != nil {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE recruit_links SET revoked_at = ? WHERE id = ?", stamp(now), id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "recruit.link_revoke", recruitTarget(list[0]), nil)
	})
}

func recruitLinkByToken(ctx context.Context, q querier, token string, now time.Time) (RecruitLink, error) {
	list, err := scanRecruitLinks(ctx, q, "WHERE token_hash = ?", auth.HashToken(token))
	if err != nil {
		return RecruitLink{}, err
	}
	if len(list) == 0 || !list[0].Usable(now) {
		return RecruitLink{}, ErrNoRecruitLink
	}
	return list[0], nil
}

func (s *Store) RecruitLinkByToken(ctx context.Context, token string, now time.Time) (RecruitLink, error) {
	return recruitLinkByToken(ctx, s.db, token, now)
}

type RecruitApplicationSettings struct {
	Name      string
	Email     string
	Discord   string
	StreamURL *string
	Message   *string
}

type RecruitApplication struct {
	ID int64
	RecruitApplicationSettings
	Kind      string
	LinkLabel *string
	CreatedAt string
	Status    string
	HandledAt *string
	Test      *JudgeTest
}

// Apply records an application through a usable link of kind and counts the
// use. A judge candidate gets a judge test link, if there are active
// questions; its token comes back, "" otherwise.
func (s *Store) Apply(ctx context.Context, token, kind string, app RecruitApplicationSettings, now time.Time) (string, error) {
	var testToken string
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		l, err := recruitLinkByToken(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if l.Kind != kind {
			return ErrNoRecruitLink
		}
		var testID *int64
		if kind == "judge" {
			active, err := judgeQuestions(ctx, tx, "WHERE active")
			if err != nil {
				return err
			}
			if len(active) > 0 {
				email := NormalizeEmail(app.Email)
				t, tok, err := createJudgeTest(ctx, tx, active, app.Name, &email, RecruitTestPassPercent, now.AddDate(0, 0, RecruitTestDays), nil, now)
				if err != nil {
					return err
				}
				testID, testToken = &t.ID, tok
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recruit_applications (link_id, kind, name, email, discord, stream_url, message,
			judge_test_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, l.ID, kind, app.Name, NormalizeEmail(app.Email), app.Discord,
			app.StreamURL, app.Message, testID, stamp(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE recruit_links SET uses = uses + 1 WHERE id = ?", l.ID); err != nil {
			return err
		}
		return audit(ctx, tx, nil, "recruit.apply", recruitTarget(l), map[string]any{"kind": kind, "test": testID != nil})
	})
	return testToken, err
}

func (s *Store) RecruitApplications(ctx context.Context) ([]RecruitApplication, error) {
	return recruitApplications(ctx, s.db, "")
}

func recruitApplications(ctx context.Context, q querier, where string, args ...any) ([]RecruitApplication, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.kind, a.name, a.email, a.discord, a.stream_url, a.message, l.label, a.created_at,
		a.status, a.handled_at, a.judge_test_id FROM recruit_applications a LEFT JOIN recruit_links l ON l.id = a.link_id `+where+`
		ORDER BY a.status = 'open' DESC, a.created_at DESC, a.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []RecruitApplication{}
	var testIDs []*int64
	for rows.Next() {
		var a RecruitApplication
		var testID *int64
		if err := rows.Scan(&a.ID, &a.Kind, &a.Name, &a.Email, &a.Discord, &a.StreamURL, &a.Message, &a.LinkLabel, &a.CreatedAt,
			&a.Status, &a.HandledAt, &testID); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
		testIDs = append(testIDs, testID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, id := range testIDs {
		if id == nil {
			continue
		}
		t, err := scanJudgeTest(q.QueryRowContext(ctx, judgeTestQuery+" WHERE id = ?", *id))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			out[i].Test = &t
		}
	}
	return out, nil
}

func applicationTarget(a RecruitApplication) string {
	return "Bewerbung " + strconv.FormatInt(a.ID, 10)
}

func openApplication(ctx context.Context, tx *sql.Tx, id int64) (RecruitApplication, error) {
	list, err := recruitApplications(ctx, tx, "WHERE a.id = ?", id)
	if err != nil {
		return RecruitApplication{}, err
	}
	if len(list) == 0 {
		return RecruitApplication{}, ErrNoRecruitApplication
	}
	if list[0].Status != "open" {
		return list[0], ErrApplicationHandled
	}
	return list[0], nil
}

// InviteApplicant gives the applicant the application's role: an invite for
// a new or pending account, whose token comes back, or the role at once for
// an active one ("" then).
func (s *Store) InviteApplicant(ctx context.Context, id int64, by *int64, now time.Time) (RecruitApplication, string, error) {
	var token string
	var a RecruitApplication
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var err error
		if a, err = openApplication(ctx, tx, id); err != nil {
			return err
		}
		acc, err := scanAccount(ctx, tx, "email = ?", a.Email)
		switch {
		case err == nil && acc.PasswordHash != "":
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO account_roles (account_id, role) VALUES (?, ?)", acc.ID, a.Kind); err != nil {
				return err
			}
		case err == nil || errors.Is(err, ErrNoAccount):
			if _, token, err = invite(ctx, tx, a.Email, []string{a.Kind}, by, now); err != nil {
				return err
			}
		default:
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE recruit_applications SET status = 'invited', handled_at = ?, handled_by = ? WHERE id = ?",
			stamp(now), by, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "recruit.invite", applicationTarget(a), map[string]any{"kind": a.Kind})
	})
	return a, token, err
}

func (s *Store) DeclineApplication(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		a, err := openApplication(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE recruit_applications SET status = 'declined', handled_at = ?, handled_by = ? WHERE id = ?",
			stamp(now), by, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "recruit.decline", applicationTarget(a), map[string]any{"kind": a.Kind})
	})
}

func (s *Store) DeleteApplication(ctx context.Context, id int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM recruit_applications WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoRecruitApplication
			}
			return err
		}
		return audit(ctx, tx, by, "recruit.delete", "Bewerbung "+strconv.FormatInt(id, 10), nil)
	})
}

// PruneRecruitApplications deletes applications past RecruitHandledDays
// after handling, or RecruitOpenDays after they came in.
func (s *Store) PruneRecruitApplications(ctx context.Context, now time.Time) (int64, error) {
	var n int64
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM recruit_applications WHERE handled_at < ? OR created_at < ?",
			stamp(now.AddDate(0, 0, -RecruitHandledDays)), stamp(now.AddDate(0, 0, -RecruitOpenDays)))
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return n, err
}

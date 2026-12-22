package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The league fee per team and season (Regelwerk §1.2 (6)): status only,
// nothing is paid through Inkwell.

const (
	FeeDivision1 = 20000
	FeeDivision2 = 6000
)

var BillingStatuses = []string{"open", "invoiced", "paid", "waived"}

func DefaultFee(division int) int {
	if division == 1 {
		return FeeDivision1
	}
	return FeeDivision2
}

type BillingSettings struct {
	Status      string
	AmountCents *int
	PaidOn      *string
	Note        *string
}

type TeamBilling struct {
	Team          MatchTeam
	Division      int
	Status        string
	AmountCents   int
	DefaultAmount int
	// Amount is the set one; nil means the division's fee.
	AmountSet *int
	PaidOn    *string
	Note      *string
	UpdatedAt *string
	Overdue   bool
}

const billingQuery = `
	SELECT t.id, t.slug, t.name, st.division, coalesce(b.status, 'open'), b.amount_cents, b.paid_on, b.note, b.updated_at
	FROM season_teams st
	JOIN teams t ON t.id = st.team_id
	LEFT JOIN team_billing b ON b.season_id = st.season_id AND b.team_id = st.team_id
	WHERE st.season_id = ?1 AND NOT st.is_qualifier`

func scanBilling(row interface{ Scan(...any) error }, dueOn *string, now time.Time) (TeamBilling, error) {
	var b TeamBilling
	err := row.Scan(&b.Team.ID, &b.Team.Slug, &b.Team.Name, &b.Division, &b.Status, &b.AmountSet, &b.PaidOn, &b.Note, &b.UpdatedAt)
	b.DefaultAmount = DefaultFee(b.Division)
	b.AmountCents = b.DefaultAmount
	if b.AmountSet != nil {
		b.AmountCents = *b.AmountSet
	}
	b.Overdue = dueOn != nil && now.In(berlin).Format("2006-01-02") >= *dueOn && (b.Status == "open" || b.Status == "invoiced")
	return b, err
}

// FeeDueOn is the first matchday's start; the fee is due before it (§1.2 (7)). Nil without
// dated matchdays, and in a dach2027 season: its concept sets no fee and no due date.
func (s *Store) FeeDueOn(ctx context.Context, seasonID int64) (*string, error) {
	return feeDueOn(ctx, s.db, seasonID)
}

func feeDueOn(ctx context.Context, q querier, seasonID int64) (*string, error) {
	var due *string
	err := q.QueryRowContext(ctx, `SELECT min(md.date_from) FROM matchdays md JOIN seasons s ON s.id = md.season_id
		WHERE md.season_id = ? AND s.competition_format <> 'dach2027'`, seasonID).Scan(&due)
	return due, err
}

func (s *Store) SeasonBilling(ctx context.Context, seasonID int64, now time.Time) (*string, []TeamBilling, error) {
	due, err := s.FeeDueOn(ctx, seasonID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, billingQuery+" ORDER BY st.division, lower(t.name), t.id", seasonID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []TeamBilling{}
	for rows.Next() {
		b, err := scanBilling(rows, due, now)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, b)
	}
	return due, out, rows.Err()
}

// TeamBillingFor is the team's fee in the season, ErrNoEntry if it isn't entered (or only as qualifier).
func (s *Store) TeamBillingFor(ctx context.Context, seasonID, teamID int64, now time.Time) (*string, TeamBilling, error) {
	due, err := s.FeeDueOn(ctx, seasonID)
	if err != nil {
		return nil, TeamBilling{}, err
	}
	b, err := scanBilling(s.db.QueryRowContext(ctx, billingQuery+" AND st.team_id = ?2", seasonID, teamID), due, now)
	if errors.Is(err, sql.ErrNoRows) {
		return due, b, ErrNoEntry
	}
	return due, b, err
}

func auditBilling(b BillingSettings) map[string]any {
	d := map[string]any{"status": b.Status, "amountCents": nil, "paidOn": nil, "note": nil}
	if b.AmountCents != nil {
		d["amountCents"] = *b.AmountCents
	}
	if b.PaidOn != nil {
		d["paidOn"] = *b.PaidOn
	}
	if b.Note != nil {
		d["note"] = *b.Note
	}
	return d
}

func (s *Store) SetBilling(ctx context.Context, seasonID, teamID int64, b BillingSettings, by *int64, now time.Time) (TeamBilling, error) {
	var out TeamBilling
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		due, err := feeDueOn(ctx, tx, seasonID)
		if err != nil {
			return err
		}
		old, err := scanBilling(tx.QueryRowContext(ctx, billingQuery+" AND st.team_id = ?2", seasonID, teamID), due, now)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoEntry
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO team_billing (season_id, team_id, status, amount_cents, paid_on, note, updated_at, updated_by)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)
			ON CONFLICT (season_id, team_id) DO UPDATE SET status = excluded.status, amount_cents = excluded.amount_cents,
				paid_on = excluded.paid_on, note = excluded.note, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			seasonID, teamID, b.Status, b.AmountCents, b.PaidOn, b.Note, stamp(now), by); err != nil {
			return err
		}
		var season string
		if err := tx.QueryRowContext(ctx, "SELECT name FROM seasons WHERE id = ?", seasonID).Scan(&season); err != nil {
			return err
		}
		diff := changed(auditBilling(BillingSettings{old.Status, old.AmountSet, old.PaidOn, old.Note}), auditBilling(b))
		if len(diff["to"].(map[string]any)) > 0 {
			if err := audit(ctx, tx, by, "billing.update", old.Team.Name+" · "+season, diff); err != nil {
				return err
			}
		}
		out, err = scanBilling(tx.QueryRowContext(ctx, billingQuery+" AND st.team_id = ?2", seasonID, teamID), due, now)
		return err
	})
	return out, err
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The shipping address for the kit the league sends a judge or streamer,
// keyed by their account.

var ErrNoKit = errors.New("account has no shipping address")

// Kit is what is stored of an account's shipping address; Address is sealed
// (secretbox) and nil once shipped or deleted.
type Kit struct {
	Address   []byte
	UpdatedAt *string
	ShippedAt *string
}

func (s *Store) Kit(ctx context.Context, accountID int64) (Kit, error) {
	var k Kit
	err := s.db.QueryRowContext(ctx, "SELECT address, updated_at, shipped_at FROM kit_addresses WHERE account_id = ?", accountID).
		Scan(&k.Address, &k.UpdatedAt, &k.ShippedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return k, nil
	}
	return k, err
}

// SaveKit stores a sealed address; saving one after shipping starts over.
func (s *Store) SaveKit(ctx context.Context, accountID int64, sealed []byte, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO kit_addresses (account_id, address, updated_at, shipped_at) VALUES (?, ?, ?, NULL)
			ON CONFLICT (account_id) DO UPDATE SET address = excluded.address, updated_at = excluded.updated_at, shipped_at = NULL`,
			accountID, sealed, stamp(now))
		return err
	})
}

func (s *Store) DeleteKit(ctx context.Context, accountID int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE kit_addresses SET address = NULL, updated_at = NULL WHERE account_id = ?", accountID)
		return err
	})
}

// kitTarget is the email of the account with role, as the audit names it.
func kitTarget(ctx context.Context, q querier, accountID int64, role string) (string, error) {
	var email string
	err := q.QueryRowContext(ctx, `SELECT a.email FROM accounts a JOIN account_roles r ON r.account_id = a.id AND r.role = ?
		WHERE a.id = ?`, role, accountID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoAccount
	}
	return email, err
}

// RevealKit gives an admin the sealed address of an account with role and
// records that they looked.
func (s *Store) RevealKit(ctx context.Context, accountID int64, role string, by *int64) ([]byte, error) {
	var sealed []byte
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := kitTarget(ctx, tx, accountID, role)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, "SELECT address FROM kit_addresses WHERE account_id = ? AND address IS NOT NULL", accountID).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoKit
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "kit.viewed", target, map[string]any{"role": role})
	})
	return sealed, err
}

// ShipKit marks the kit as sent and deletes the address with it.
func (s *Store) ShipKit(ctx context.Context, accountID int64, role string, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := kitTarget(ctx, tx, accountID, role)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "UPDATE kit_addresses SET address = NULL, shipped_at = ? WHERE account_id = ? AND address IS NOT NULL",
			stamp(now), accountID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoKit
			}
			return err
		}
		return audit(ctx, tx, by, "kit.shipped", target, map[string]any{"role": role})
	})
}

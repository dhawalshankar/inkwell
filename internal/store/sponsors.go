package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The league's sponsors (/sponsoren), in the order admins give them.

var (
	ErrNoSponsor   = errors.New("no such sponsor")
	ErrSponsorSlug = errors.New("sponsor slug taken")
)

var SponsorTiers = []string{"main", "gold", "silver", "partner"}

type SponsorSettings struct {
	Slug        string
	Name        string
	Tier        string
	Tagline     *string
	Description string
	URL         *string
	Active      bool
}

type Sponsor struct {
	ID int64
	SponsorSettings
	LogoPath *string
	Position int
}

const sponsorQuery = "SELECT id, slug, name, tier, tagline, description, url, active, logo_path, position FROM sponsors"

func scanSponsors(ctx context.Context, q querier, where string, args ...any) ([]Sponsor, error) {
	rows, err := q.QueryContext(ctx, sponsorQuery+" "+where+" ORDER BY position, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sponsor{}
	for rows.Next() {
		var sp Sponsor
		if err := rows.Scan(&sp.ID, &sp.Slug, &sp.Name, &sp.Tier, &sp.Tagline, &sp.Description, &sp.URL, &sp.Active, &sp.LogoPath, &sp.Position); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func oneSponsor(ctx context.Context, q querier, where string, args ...any) (Sponsor, error) {
	list, err := scanSponsors(ctx, q, where, args...)
	if err != nil {
		return Sponsor{}, err
	}
	if len(list) == 0 {
		return Sponsor{}, ErrNoSponsor
	}
	return list[0], nil
}

func (s *Store) Sponsors(ctx context.Context) ([]Sponsor, error) { return scanSponsors(ctx, s.db, "") }

func (s *Store) ActiveSponsors(ctx context.Context) ([]Sponsor, error) {
	return scanSponsors(ctx, s.db, "WHERE active")
}

func (s *Store) ActiveSponsor(ctx context.Context, slug string) (Sponsor, error) {
	return oneSponsor(ctx, s.db, "WHERE slug = ? AND active", slug)
}

func (s *Store) Sponsor(ctx context.Context, id int64) (Sponsor, error) {
	return oneSponsor(ctx, s.db, "WHERE id = ?", id)
}

func sponsorTarget(slug string) string { return "Sponsor " + slug }

func auditSponsor(sp SponsorSettings) map[string]any {
	return map[string]any{"slug": sp.Slug, "name": sp.Name, "tier": sp.Tier, "tagline": deref(sp.Tagline), "url": deref(sp.URL),
		"active": sp.Active, "descriptionLength": utf8.RuneCountInString(sp.Description)}
}

func sponsorWriteErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: sponsors.slug") {
		return ErrSponsorSlug
	}
	return err
}

func (s *Store) CreateSponsor(ctx context.Context, sp SponsorSettings, by *int64, now time.Time) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO sponsors (slug, name, tier, tagline, description, url, active, position, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT coalesce(max(position), 0) + 1 FROM sponsors), ?) RETURNING id`,
			sp.Slug, sp.Name, sp.Tier, sp.Tagline, sp.Description, sp.URL, sp.Active, stamp(now)).Scan(&id)
		if err := sponsorWriteErr(err); err != nil {
			return err
		}
		return audit(ctx, tx, by, "sponsor.create", sponsorTarget(sp.Slug), auditSponsor(sp))
	})
	return id, err
}

func (s *Store) UpdateSponsor(ctx context.Context, id int64, sp SponsorSettings, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := oneSponsor(ctx, tx, "WHERE id = ?", id)
		if err != nil {
			return err
		}
		detail := changed(auditSponsor(old.SponsorSettings), auditSponsor(sp))
		if len(detail["to"].(map[string]any)) == 0 && old.Description == sp.Description {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE sponsors SET slug = ?, name = ?, tier = ?, tagline = ?, description = ?, url = ?, active = ?,
			updated_at = ? WHERE id = ?`, sp.Slug, sp.Name, sp.Tier, sp.Tagline, sp.Description, sp.URL, sp.Active, stamp(now), id)
		if err := sponsorWriteErr(err); err != nil {
			return err
		}
		return audit(ctx, tx, by, "sponsor.update", sponsorTarget(sp.Slug), detail)
	})
}

func (s *Store) DeleteSponsor(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var slug string
		err := tx.QueryRowContext(ctx, "DELETE FROM sponsors WHERE id = ? RETURNING slug", id).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoSponsor
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "sponsor.delete", sponsorTarget(slug), nil)
	})
}

// OrderSponsors puts the sponsors in the order of ids, which must name each once.
func (s *Store) OrderSponsors(ctx context.Context, ids []int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		all, err := scanSponsors(ctx, tx, "")
		if err != nil {
			return err
		}
		known := map[int64]bool{}
		for _, sp := range all {
			known[sp.ID] = true
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if !known[id] || seen[id] {
				return ErrNoSponsor
			}
			seen[id] = true
		}
		if len(ids) != len(all) {
			return ErrNoSponsor
		}
		order := make([]string, len(ids))
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx, "UPDATE sponsors SET position = ? WHERE id = ?", i+1, id); err != nil {
				return err
			}
			order[i] = strconv.FormatInt(id, 10)
		}
		return audit(ctx, tx, by, "sponsor.order", "Sponsoren", map[string]any{"order": strings.Join(order, ",")})
	})
}

func (s *Store) SetSponsorLogo(ctx context.Context, id int64, rel *string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var slug string
		err := tx.QueryRowContext(ctx, "UPDATE sponsors SET logo_path = ? WHERE id = ? RETURNING slug", rel, id).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoSponsor
		}
		if err != nil {
			return err
		}
		action := "sponsor.logo"
		if rel == nil {
			action = "sponsor.logo_remove"
		}
		return audit(ctx, tx, by, action, sponsorTarget(slug), nil)
	})
}

// SponsorLogo is the logo of an active sponsor.
func (s *Store) SponsorLogo(ctx context.Context, slug string) (string, bool, error) {
	var rel *string
	err := s.db.QueryRowContext(ctx, "SELECT logo_path FROM sponsors WHERE slug = ? AND active", slug).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && rel == nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return *rel, true, nil
}

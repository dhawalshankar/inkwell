package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Consent to publish personal data (migration 023): a team's links, Discord
// and its players' photos are public only once one of its managers agreed; a
// streamer's photo, bio and links once the streamer did. Names, results,
// decklists and logos are public regardless.

type Consent struct {
	At string
	By *int64
	// The account's name (nil if it has none) and email.
	ByName, ByEmail *string
}

// photoTeam is the team whose consent covers the photo of players row pl: its
// league team in the current season, else in its latest season on a roster;
// without any league roster, its team in the latest qualifier it played.
const photoTeam = `coalesce(
	(SELECT r.team_id FROM rosters r JOIN seasons se ON se.id = r.season_id WHERE r.player_id = pl.id
	 ORDER BY se.is_current DESC, coalesce(se.starts_on, '') DESC, se.id DESC LIMIT 1),
	(SELECT pa.team_id FROM t_roster tr JOIN participants pa ON pa.id = tr.participant_id JOIN tournaments tn ON tn.id = pa.tournament_id
	 WHERE tr.player_id = pl.id ORDER BY coalesce(tn.starts_at, tn.created_at) DESC, tn.id DESC, pa.id DESC LIMIT 1))`

// shownPhoto is the photo a public page shows of players row pl.
const shownPhoto = `(CASE WHEN EXISTS (SELECT 1 FROM teams ct WHERE ct.id = ` + photoTeam + ` AND ct.publish_consent_at IS NOT NULL)
	THEN pl.image_path END)`

// teamConsentColumns are teams row t's consent, scanned by consentScan.
const teamConsentColumns = `t.publish_consent_at, t.publish_consent_by,
	(SELECT nullif(a.name, '') FROM accounts a WHERE a.id = t.publish_consent_by),
	(SELECT a.email FROM accounts a WHERE a.id = t.publish_consent_by)`

type consentScan struct {
	at              sql.NullString
	by              *int64
	byName, byEmail *string
}

func (c *consentScan) dest() []any { return []any{&c.at, &c.by, &c.byName, &c.byEmail} }

func (c *consentScan) consent() *Consent {
	if !c.at.Valid {
		return nil
	}
	return &Consent{At: c.at.String, By: c.by, ByName: c.byName, ByEmail: c.byEmail}
}

// setConsent gives (at now, by by) or withdraws the consent of a teams or
// streamers row that exists. Giving it again keeps the first time.
func setConsent(ctx context.Context, tx *sql.Tx, table string, id int64, consent bool, by *int64, now time.Time) (changed bool, err error) {
	var given bool
	if err := tx.QueryRowContext(ctx, "SELECT publish_consent_at IS NOT NULL FROM "+table+" WHERE id = ?", id).Scan(&given); err != nil || given == consent {
		return false, err
	}
	var at any
	if consent {
		at = stamp(now)
	} else {
		by = nil
	}
	_, err = tx.ExecContext(ctx, "UPDATE "+table+" SET publish_consent_at = ?, publish_consent_by = ? WHERE id = ?", at, by, id)
	return err == nil, err
}

func consentAction(area string, consent bool) string {
	if consent {
		return area + ".consent"
	}
	return area + ".consent_withdraw"
}

// SetTeamConsent gives or withdraws the team's consent; by is the manager or
// admin doing it.
func (s *Store) SetTeamConsent(ctx context.Context, teamID int64, consent bool, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		name, err := teamName(ctx, tx, teamID)
		if err != nil {
			return err
		}
		changed, err := setConsent(ctx, tx, "teams", teamID, consent, by, now)
		if err != nil || !changed {
			return err
		}
		return audit(ctx, tx, by, consentAction("team", consent), name, nil)
	})
}

func (s *Store) SetStreamerConsent(ctx context.Context, streamerID int64, consent bool, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		st, err := streamerWhere(ctx, tx, "id = ?", streamerID)
		if err != nil {
			return err
		}
		changed, err := setConsent(ctx, tx, "streamers", streamerID, consent, by, now)
		if err != nil || !changed {
			return err
		}
		return audit(ctx, tx, by, consentAction("streamer", consent), st.Name, nil)
	})
}

// PlayerPhotoFor is the photo file of the player with this slug, relative to
// the data directory, if accountID (0: nobody logged in) may see it: everyone
// once it is public, else admins, the managers of the team whose consent it
// waits for and those of a team the player plays for in a qualifier that isn't
// over (they upload its photos). ok is false
// if there is no such photo or the account may not see it.
func (s *Store) PlayerPhotoFor(ctx context.Context, slug string, accountID int64, admin bool) (path string, public, ok bool, err error) {
	var p sql.NullString
	var managed bool
	err = s.db.QueryRowContext(ctx, `
		SELECT pl.image_path, `+shownPhoto+` IS NOT NULL,
		       ?3 OR EXISTS (SELECT 1 FROM team_managers tm WHERE tm.account_id = ?2 AND (tm.team_id = `+photoTeam+`
		             OR tm.team_id IN (SELECT pa.team_id FROM t_roster tr JOIN participants pa ON pa.id = tr.participant_id
		                JOIN tournaments tn ON tn.id = pa.tournament_id WHERE tr.player_id = pl.id AND tn.status <> 'complete')))
		FROM players pl WHERE pl.slug = ?1`, slug, accountID, admin).Scan(&p, &public, &managed)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !p.Valid {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	return p.String, public, public || managed, nil
}

// StreamerPhotoFor is the stored photo of the streamer with this slug, if
// accountID (0: nobody logged in) may see it: everyone while the profile is
// public and the streamer agreed, else admins and the streamer.
func (s *Store) StreamerPhotoFor(ctx context.Context, slug string, accountID int64, admin bool) (path string, public, ok bool, err error) {
	var p *string
	var own bool
	err = s.db.QueryRowContext(ctx, `SELECT photo_path, public AND publish_consent_at IS NOT NULL, ?3 OR coalesce(account_id = ?2, 0)
		FROM streamers WHERE slug = ?1`, slug, accountID, admin).Scan(&p, &public, &own)
	if errors.Is(err, sql.ErrNoRows) || err == nil && p == nil {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	return *p, public, public || own, nil
}

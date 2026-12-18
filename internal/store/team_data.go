package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// What a team's managers keep for the league office and may ask for: the
// team's shipping and billing address (team_addresses) and the export of
// everything personal stored about the account and the team (DSGVO Art. 15).

var (
	ErrNoAddress   = errors.New("team has no such address")
	ErrAddressKind = errors.New("unknown kind of address")
)

// AddressKinds are the addresses a team keeps: where prizes go, and who the
// invoice for the season fee is made out to.
var AddressKinds = []string{"shipping", "billing"}

func checkAddressKind(kind string) error {
	for _, k := range AddressKinds {
		if k == kind {
			return nil
		}
	}
	return ErrAddressKind
}

// TeamAddress is a stored address, sealed (secretbox).
type TeamAddress struct {
	Kind      string
	Address   []byte
	UpdatedAt string
}

func teamAddresses(ctx context.Context, q querier, teamID int64) ([]TeamAddress, error) {
	rows, err := q.QueryContext(ctx, "SELECT kind, address, updated_at FROM team_addresses WHERE team_id = ? ORDER BY kind", teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamAddress{}
	for rows.Next() {
		var a TeamAddress
		if err := rows.Scan(&a.Kind, &a.Address, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) TeamAddresses(ctx context.Context, teamID int64) ([]TeamAddress, error) {
	return teamAddresses(ctx, s.db, teamID)
}

// SaveTeamAddress stores the team's sealed address of that kind. The audit
// entry says that it changed, never what it is.
func (s *Store) SaveTeamAddress(ctx context.Context, teamID int64, kind string, sealed []byte, by *int64, now time.Time) error {
	if err := checkAddressKind(kind); err != nil {
		return err
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		name, err := teamName(ctx, tx, teamID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO team_addresses (team_id, kind, address, updated_at, updated_by) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (team_id, kind) DO UPDATE SET address = excluded.address, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			teamID, kind, sealed, stamp(now), by); err != nil {
			return err
		}
		return audit(ctx, tx, by, "team.address_save", name, map[string]any{"kind": kind})
	})
}

func (s *Store) DeleteTeamAddress(ctx context.Context, teamID int64, kind string, by *int64) error {
	if err := checkAddressKind(kind); err != nil {
		return err
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		name, err := teamName(ctx, tx, teamID)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM team_addresses WHERE team_id = ? AND kind = ?", teamID, kind)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoAddress
			}
			return err
		}
		return audit(ctx, tx, by, "team.address_delete", name, map[string]any{"kind": kind})
	})
}

// RevealTeamAddresses gives an admin the team's sealed addresses and records
// that they looked.
func (s *Store) RevealTeamAddresses(ctx context.Context, teamID int64, by *int64) ([]TeamAddress, error) {
	var out []TeamAddress
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		name, err := teamName(ctx, tx, teamID)
		if err != nil {
			return err
		}
		if out, err = teamAddresses(ctx, tx, teamID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "team.address_viewed", name, nil)
	})
	return out, err
}

// MatchCrew is who judges and streams a match, and where to watch it. A
// streamer without a public profile isn't named, as on the public pages.
type MatchCrew struct {
	Judge     *string
	Streamer  *string
	StreamURL *string
	VodURL    *string
}

// TeamMatchCrew is the crew of the team's matches in a season, by match id.
func (s *Store) TeamMatchCrew(ctx context.Context, teamID, seasonID int64) (map[int64]MatchCrew, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.id, nullif(ja.name, ''), CASE WHEN st.public THEN st.name END,
		coalesce(m.stream_url,
		         CASE WHEN x.channel IN ('ltd1', 'ltd2') THEN (SELECT 'https://www.twitch.tv/' || login FROM twitch_channels WHERE channel = x.channel)
		              WHEN x.channel = 'own' AND st.public THEN coalesce(st.stream_url, st.twitch) END),
		m.vod_url
		FROM matches m
		LEFT JOIN accounts ja ON ja.id = m.judge_id
		LEFT JOIN streams x ON x.match_id = m.id
		LEFT JOIN streamers st ON st.id = x.streamer_id
		WHERE m.season_id = ?1 AND ?2 IN (m.team_a, m.team_b)`, seasonID, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]MatchCrew{}
	for rows.Next() {
		var id int64
		var c MatchCrew
		if err := rows.Scan(&id, &c.Judge, &c.Streamer, &c.StreamURL, &c.VodURL); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

// records runs a query and gives each row as a map by column name, for the
// export, whose shape is simply what is stored.
func records(ctx context.Context, q querier, query string, args ...any) ([]map[string]any, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		rec := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			rec[c] = vals[i]
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DataExport is everything personal stored about an account and a team it
// manages, section by section. Addresses come sealed, for the caller to open.
type DataExport struct {
	Sections  map[string][]map[string]any
	Addresses []TeamAddress
}

// ExportTeamData collects the export for the account and the team and
// records that it was made. Other people's accounts appear only by name,
// and nothing the team's managers can't see elsewhere is added.
func (s *Store) ExportTeamData(ctx context.Context, accountID, teamID int64) (*DataExport, error) {
	d := &DataExport{Sections: map[string][]map[string]any{}}
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		name, err := teamName(ctx, tx, teamID)
		if err != nil {
			return err
		}
		sections := []struct {
			key, query string
			args       []any
		}{
			{"account", `SELECT a.email, a.name, a.created_at AS createdAt, a.password_at AS passwordSetAt, a.disabled_at AS disabledAt,
				(SELECT group_concat(role, ', ') FROM account_roles WHERE account_id = a.id) AS roles
				FROM accounts a WHERE a.id = ?`, []any{accountID}},
			{"sessions", `SELECT created_at AS createdAt, last_seen_at AS lastSeenAt, expires_at AS expiresAt
				FROM sessions WHERE account_id = ? ORDER BY created_at`, []any{accountID}},
			{"activity", `SELECT at, action, target, detail FROM audit_log WHERE account_id = ? ORDER BY id`, []any{accountID}},
			{"team", `SELECT t.slug, t.name, t.short, t.discord, t.founded, t.homepage, t.instagram, t.twitch, t.youtube, t.twitter_x AS twitterX,
				t.logo_path IS NOT NULL AS hasLogo, t.edited_at AS editedAt, t.publish_consent_at AS publishConsentAt,
				nullif(a.name, '') AS publishConsentBy
				FROM teams t LEFT JOIN accounts a ON a.id = t.publish_consent_by WHERE t.id = ?`, []any{teamID}},
			// The other managers by name only: their addresses are theirs.
			{"managers", `SELECT a.name, tm.added_at AS addedAt FROM team_managers tm JOIN accounts a ON a.id = tm.account_id
				WHERE tm.team_id = ? ORDER BY tm.added_at, a.id`, []any{teamID}},
			{"seasons", `SELECT se.name AS season, st.division FROM season_teams st JOIN seasons se ON se.id = st.season_id
				WHERE st.team_id = ? ORDER BY se.id`, []any{teamID}},
			{"roster", `SELECT se.name AS season, p.name, p.nickname, p.discord, r.role, p.image_path IS NOT NULL AS hasPhoto,
				p.edited_at AS editedAt
				FROM rosters r JOIN players p ON p.id = r.player_id JOIN seasons se ON se.id = r.season_id
				WHERE r.team_id = ? AND p.erased_at IS NULL ORDER BY se.id, lower(p.name)`, []any{teamID}},
			{"fees", `SELECT se.name AS season, b.status, b.amount_cents AS amountCents, b.paid_on AS paidOn, b.note, b.updated_at AS updatedAt
				FROM team_billing b JOIN seasons se ON se.id = b.season_id WHERE b.team_id = ? ORDER BY se.id`, []any{teamID}},
			{"availability", `SELECT starts_at AS startsAt, ends_at AS endsAt, note, created_at AS createdAt
				FROM schedule_slots WHERE team_id = ? ORDER BY starts_at`, []any{teamID}},
			{"dateProposals", `SELECT p.match_id AS matchId, p.starts_at AS startsAt, p.status, p.by_default AS byDefault,
				p.created_at AS createdAt, nullif(a.name, '') AS createdBy, p.decided_at AS decidedAt
				FROM schedule_proposals p LEFT JOIN accounts a ON a.id = p.created_by WHERE p.team_id = ? ORDER BY p.id`, []any{teamID}},
			{"chatMessages", `SELECT c.match_id AS matchId, c.created_at AS createdAt, nullif(a.name, '') AS author, c.body
				FROM match_chat c LEFT JOIN accounts a ON a.id = c.account_id
				WHERE c.team_id = ?1 OR c.account_id = ?2 ORDER BY c.id`, []any{teamID, accountID}},
			{"surveyAnswers", `SELECT sv.title AS survey, r.answers, r.submitted_at AS submittedAt, nullif(a.name, '') AS submittedBy
				FROM survey_responses r JOIN surveys sv ON sv.id = r.survey_id LEFT JOIN accounts a ON a.id = r.submitted_by
				WHERE r.team_id = ? ORDER BY r.submitted_at`, []any{teamID}},
			// Without the judge's note, which the team sees nowhere else either.
			{"warnings", `SELECT w.issued_at AS issuedAt, p.name AS player, c.name AS category, c.penalty, w.revoked_at AS revokedAt
				FROM warnings w JOIN warning_categories c ON c.id = w.category_id LEFT JOIN players p ON p.id = w.player_id
				WHERE w.team_id = ? ORDER BY w.issued_at, w.id`, []any{teamID}},
		}
		for _, sec := range sections {
			if d.Sections[sec.key], err = records(ctx, tx, sec.query, sec.args...); err != nil {
				return err
			}
		}
		if d.Addresses, err = teamAddresses(ctx, tx, teamID); err != nil {
			return err
		}
		return audit(ctx, tx, &accountID, "team.data_export", name, nil)
	})
	return d, err
}

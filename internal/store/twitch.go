package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"inkwell/internal/auth"
)

// The league's Twitch channels (ltd1/ltd2), connected by an admin through
// OAuth. Tokens arrive sealed; nothing here sees them in plaintext.

var (
	ErrNoTwitch    = errors.New("twitch channel not connected")
	ErrTwitchState = errors.New("unknown, expired or foreign oauth state")
)

var LeagueChannels = []string{"ltd1", "ltd2"}

const twitchStateLife = 10 * time.Minute

type TwitchChannel struct {
	Channel       string
	BroadcasterID string
	Login         string
	Tokens        []byte
	ExpiresAt     string
	ConnectedAt   string
}

const twitchColumns = "channel, broadcaster_id, login, tokens, expires_at, connected_at"

func scanTwitch(row interface{ Scan(...any) error }) (TwitchChannel, error) {
	var c TwitchChannel
	err := row.Scan(&c.Channel, &c.BroadcasterID, &c.Login, &c.Tokens, &c.ExpiresAt, &c.ConnectedAt)
	return c, err
}

func (s *Store) ConnectedTwitch(ctx context.Context) (map[string]TwitchChannel, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+twitchColumns+" FROM twitch_channels")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]TwitchChannel{}
	for rows.Next() {
		c, err := scanTwitch(rows)
		if err != nil {
			return nil, err
		}
		out[c.Channel] = c
	}
	return out, rows.Err()
}

func (s *Store) TwitchChannel(ctx context.Context, channel string) (TwitchChannel, error) {
	c, err := scanTwitch(s.db.QueryRowContext(ctx, "SELECT "+twitchColumns+" FROM twitch_channels WHERE channel = ?", channel))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoTwitch
	}
	return c, err
}

// CreateTwitchState starts a connect for accountID and returns the state to
// send to Twitch: of a league channel, or with channel "own" of the
// streamer's own channel. Expired states are dropped on the way.
func (s *Store) CreateTwitchState(ctx context.Context, channel string, streamerID *int64, accountID int64, now time.Time) (string, error) {
	state, hash := auth.NewToken()
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM twitch_oauth_states WHERE expires_at <= ?", stamp(now)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO twitch_oauth_states (state_hash, channel, streamer_id, account_id, expires_at) VALUES (?, ?, ?, ?, ?)",
			hash, channel, streamerID, accountID, stamp(now.Add(twitchStateLife)))
		return err
	})
	return state, err
}

// TwitchState is what a connect was started for.
type TwitchState struct {
	Channel    string
	StreamerID *int64
}

// UseTwitchState consumes a state: it works once, for the account that
// started the connect, within ten minutes.
func (s *Store) UseTwitchState(ctx context.Context, state string, accountID int64, now time.Time) (TwitchState, error) {
	var out TwitchState
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `DELETE FROM twitch_oauth_states WHERE state_hash = ? AND account_id = ? AND expires_at > ?
			RETURNING channel, streamer_id`, auth.HashToken(state), accountID, stamp(now)).Scan(&out.Channel, &out.StreamerID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTwitchState
		}
		return err
	})
	return out, err
}

// ConnectTwitch and DisconnectTwitch bump data_version: the public streams
// link a league channel by its login.
func (s *Store) ConnectTwitch(ctx context.Context, c TwitchChannel, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO twitch_channels (channel, broadcaster_id, login, tokens, expires_at, connected_at, connected_by)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (channel) DO UPDATE SET broadcaster_id = excluded.broadcaster_id, login = excluded.login,
				tokens = excluded.tokens, expires_at = excluded.expires_at, connected_at = excluded.connected_at,
				connected_by = excluded.connected_by`,
			c.Channel, c.BroadcasterID, c.Login, c.Tokens, c.ExpiresAt, stamp(now), by)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "twitch.connect", c.Channel, map[string]any{"login": c.Login})
	})
}

// SaveTwitchTokens keeps refreshed tokens, unless the channel was
// disconnected or connected anew meanwhile.
func (s *Store) SaveTwitchTokens(ctx context.Context, channel, broadcasterID string, sealed []byte, expiresAt time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE twitch_channels SET tokens = ?, expires_at = ? WHERE channel = ? AND broadcaster_id = ?",
			sealed, stamp(expiresAt), channel, broadcasterID)
		return err
	})
}

func (s *Store) DisconnectTwitch(ctx context.Context, channel string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var login string
		err := tx.QueryRowContext(ctx, "DELETE FROM twitch_channels WHERE channel = ? RETURNING login", channel).Scan(&login)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "twitch.disconnect", channel, map[string]any{"login": login})
	})
}

// AuditTwitch records an action on a match's stream (twitch.title,
// twitch.commercial, twitch.raid) after Twitch took it.
func (s *Store) AuditTwitch(ctx context.Context, by *int64, action string, matchID int64, detail map[string]any) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, err := matchTarget(ctx, tx, matchID)
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, action, target, detail)
	})
}

// A streamer's own channel (streamer_twitch). Its Channel is "own".

func (s *Store) StreamerTwitch(ctx context.Context, streamerID int64) (TwitchChannel, error) {
	c := TwitchChannel{Channel: "own"}
	err := s.db.QueryRowContext(ctx, "SELECT broadcaster_id, login, tokens, expires_at, connected_at FROM streamer_twitch WHERE streamer_id = ?", streamerID).
		Scan(&c.BroadcasterID, &c.Login, &c.Tokens, &c.ExpiresAt, &c.ConnectedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoTwitch
	}
	return c, err
}

// ConnectStreamerTwitch and DisconnectStreamerTwitch don't touch public data:
// a profile's public Twitch link is its own field.
func (s *Store) ConnectStreamerTwitch(ctx context.Context, streamerID int64, c TwitchChannel, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO streamer_twitch (streamer_id, broadcaster_id, login, tokens, expires_at, connected_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (streamer_id) DO UPDATE SET broadcaster_id = excluded.broadcaster_id, login = excluded.login,
				tokens = excluded.tokens, expires_at = excluded.expires_at, connected_at = excluded.connected_at`,
			streamerID, c.BroadcasterID, c.Login, c.Tokens, c.ExpiresAt, stamp(now))
		if err != nil {
			return err
		}
		var name string
		if err := tx.QueryRowContext(ctx, "SELECT name FROM streamers WHERE id = ?", streamerID).Scan(&name); err != nil {
			return err
		}
		return audit(ctx, tx, by, "twitch.connect", name, map[string]any{"login": c.Login, "channel": "own"})
	})
}

func (s *Store) SaveStreamerTwitchTokens(ctx context.Context, streamerID int64, broadcasterID string, sealed []byte, expiresAt time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE streamer_twitch SET tokens = ?, expires_at = ? WHERE streamer_id = ? AND broadcaster_id = ?",
			sealed, stamp(expiresAt), streamerID, broadcasterID)
		return err
	})
}

func (s *Store) DisconnectStreamerTwitch(ctx context.Context, streamerID int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		var login, name string
		err := tx.QueryRowContext(ctx, `DELETE FROM streamer_twitch WHERE streamer_id = ?
			RETURNING login, (SELECT name FROM streamers WHERE id = streamer_id)`, streamerID).Scan(&login, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "twitch.disconnect", name, map[string]any{"login": login, "channel": "own"})
	})
}

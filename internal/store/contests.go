package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/auth"
)

// Giveaways (/gewinnspiel): entries, the draw, and the winners' shipping
// addresses. Contests are public league data (Store.Write); entries are
// personal data and never public (writeAuth).

var (
	ErrNoContest        = errors.New("no such contest")
	ErrNoContestEntry   = errors.New("no such contest entry")
	ErrContestSlug      = errors.New("contest slug taken")
	ErrContestClosed    = errors.New("contest isn't open for entries")
	ErrAlreadyEntered   = errors.New("email already entered this contest")
	ErrContestNotEnded  = errors.New("contest hasn't ended yet")
	ErrNoEntriesToDraw  = errors.New("no valid entries left to draw")
	ErrNoShipToken      = errors.New("shipping link is unknown or used")
	ErrNoContestAddress = errors.New("winner has no shipping address")
	ErrNotWinner        = errors.New("entry isn't a winner")
	ErrNoOneToNotify    = errors.New("no winner waiting for a prize")
)

const (
	// Entries of a contest are deleted this long after it ended, except
	// winners whose prize is still on its way, which stay for ContestWinnerDays.
	ContestEntryDays  = 90
	ContestWinnerDays = 180
)

type ContestSettings struct {
	Slug          string
	Title         string
	Description   string
	Prize         *string
	Question      *string
	CorrectAnswer *string
	Winners       int
	StartsAt      string
	EndsAt        string
	Published     bool
}

type Contest struct {
	ID int64
	ContestSettings
	DrawnAt   *string
	CreatedAt string
	Entries   int
	Drawn     int
}

// Phase is where a contest stands at now.
func (c Contest) Phase(now time.Time) string {
	at := stamp(now)
	switch {
	case c.DrawnAt != nil:
		return "drawn"
	case at < c.StartsAt:
		return "upcoming"
	case at < c.EndsAt:
		return "open"
	}
	return "ended"
}

const contestQuery = `SELECT c.id, c.slug, c.title, c.description, c.prize, c.question, c.correct_answer, c.winners, c.starts_at,
	c.ends_at, c.published, c.drawn_at, c.created_at,
	(SELECT count(*) FROM contest_entries e WHERE e.contest_id = c.id),
	(SELECT count(*) FROM contest_entries e WHERE e.contest_id = c.id AND e.won_at IS NOT NULL)
	FROM contests c`

func scanContests(ctx context.Context, q querier, where string, args ...any) ([]Contest, error) {
	rows, err := q.QueryContext(ctx, contestQuery+" "+where+" ORDER BY c.ends_at DESC, c.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contest{}
	for rows.Next() {
		var c Contest
		if err := rows.Scan(&c.ID, &c.Slug, &c.Title, &c.Description, &c.Prize, &c.Question, &c.CorrectAnswer, &c.Winners,
			&c.StartsAt, &c.EndsAt, &c.Published, &c.DrawnAt, &c.CreatedAt, &c.Entries, &c.Drawn); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func oneContest(ctx context.Context, q querier, where string, args ...any) (Contest, error) {
	list, err := scanContests(ctx, q, where, args...)
	if err != nil {
		return Contest{}, err
	}
	if len(list) == 0 {
		return Contest{}, ErrNoContest
	}
	return list[0], nil
}

func (s *Store) Contests(ctx context.Context) ([]Contest, error) { return scanContests(ctx, s.db, "") }

// PublicContests are the published contests that have started.
func (s *Store) PublicContests(ctx context.Context, now time.Time) ([]Contest, error) {
	return scanContests(ctx, s.db, "WHERE c.published AND c.starts_at <= ?", stamp(now))
}

func (s *Store) PublicContest(ctx context.Context, slug string, now time.Time) (Contest, error) {
	return oneContest(ctx, s.db, "WHERE c.slug = ? AND c.published AND c.starts_at <= ?", slug, stamp(now))
}

func (s *Store) Contest(ctx context.Context, id int64) (Contest, error) {
	return oneContest(ctx, s.db, "WHERE c.id = ?", id)
}

func contestTarget(slug string) string { return "Gewinnspiel " + slug }

func auditContest(c ContestSettings) map[string]any {
	return map[string]any{"slug": c.Slug, "title": c.Title, "winners": c.Winners, "startsAt": c.StartsAt, "endsAt": c.EndsAt,
		"published": c.Published, "question": c.Question != nil, "correctAnswer": c.CorrectAnswer != nil,
		"descriptionLength": utf8.RuneCountInString(c.Description), "prize": deref(c.Prize)}
}

func isUniqueSlug(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: contests.slug")
}

func (s *Store) CreateContest(ctx context.Context, c ContestSettings, by *int64, now time.Time) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO contests (slug, title, description, prize, question, correct_answer, winners,
			starts_at, ends_at, published, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			c.Slug, c.Title, c.Description, c.Prize, c.Question, c.CorrectAnswer, c.Winners, c.StartsAt, c.EndsAt, c.Published, stamp(now)).Scan(&id)
		if isUniqueSlug(err) {
			return ErrContestSlug
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.create", contestTarget(c.Slug), auditContest(c))
	})
	return id, err
}

func (s *Store) UpdateContest(ctx context.Context, id int64, c ContestSettings, by *int64, now time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := oneContest(ctx, tx, "WHERE c.id = ?", id)
		if err != nil {
			return err
		}
		detail := changed(auditContest(old.ContestSettings), auditContest(c))
		if len(detail["to"].(map[string]any)) == 0 && old.Description == c.Description && eq(old.Question, c.Question) && eq(old.CorrectAnswer, c.CorrectAnswer) {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE contests SET slug = ?, title = ?, description = ?, prize = ?, question = ?, correct_answer = ?,
			winners = ?, starts_at = ?, ends_at = ?, published = ?, updated_at = ? WHERE id = ?`,
			c.Slug, c.Title, c.Description, c.Prize, c.Question, c.CorrectAnswer, c.Winners, c.StartsAt, c.EndsAt, c.Published, stamp(now), id)
		if isUniqueSlug(err) {
			return ErrContestSlug
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.update", contestTarget(c.Slug), detail)
	})
}

func (s *Store) DeleteContest(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var slug string
		err := tx.QueryRowContext(ctx, "DELETE FROM contests WHERE id = ? RETURNING slug", id).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoContest
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.delete", contestTarget(slug), nil)
	})
}

type ContestEntry struct {
	ID             int64
	ContestID      int64
	Name           string
	Email          string
	Answer         *string
	CreatedAt      string
	DisqualifiedAt *string
	WonAt          *string
	NotifiedAt     *string
	HasAddress     bool
	AddressAt      *string
	ShippedAt      *string
}

const entryQuery = `SELECT id, contest_id, name, email, answer, created_at, disqualified_at, won_at, notified_at, address IS NOT NULL,
	address_at, shipped_at FROM contest_entries`

func scanEntries(ctx context.Context, q querier, where string, args ...any) ([]ContestEntry, error) {
	rows, err := q.QueryContext(ctx, entryQuery+" "+where+" ORDER BY created_at, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContestEntry{}
	for rows.Next() {
		var e ContestEntry
		if err := rows.Scan(&e.ID, &e.ContestID, &e.Name, &e.Email, &e.Answer, &e.CreatedAt, &e.DisqualifiedAt, &e.WonAt, &e.NotifiedAt,
			&e.HasAddress, &e.AddressAt, &e.ShippedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ContestEntries(ctx context.Context, contestID int64) ([]ContestEntry, error) {
	return scanEntries(ctx, s.db, "WHERE contest_id = ?", contestID)
}

// AnswerMatches compares answers ignoring case and runs of spaces.
func AnswerMatches(answer, correct string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	return norm(answer) == norm(correct)
}

// Valid is whether the entry takes part in the draw.
func (e ContestEntry) Valid(c Contest) bool {
	if e.DisqualifiedAt != nil {
		return false
	}
	if c.CorrectAnswer != nil {
		return e.Answer != nil && AnswerMatches(*e.Answer, *c.CorrectAnswer)
	}
	return true
}

// EnterContest adds an entry to an open, published contest; an email enters once.
func (s *Store) EnterContest(ctx context.Context, slug, name, email string, answer *string, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		c, err := oneContest(ctx, tx, "WHERE c.slug = ? AND c.published", slug)
		if err != nil {
			return err
		}
		if c.Phase(now) != "open" {
			return ErrContestClosed
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO contest_entries (contest_id, name, email, answer, created_at) VALUES (?, ?, ?, ?, ?)",
			c.ID, name, NormalizeEmail(email), answer, stamp(now))
		if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrAlreadyEntered
		}
		return err
	})
}

func contestEntryTarget(ctx context.Context, tx *sql.Tx, contestID, entryID int64) (string, ContestEntry, error) {
	list, err := scanEntries(ctx, tx, "WHERE id = ? AND contest_id = ?", entryID, contestID)
	if err != nil {
		return "", ContestEntry{}, err
	}
	if len(list) == 0 {
		return "", ContestEntry{}, ErrNoContestEntry
	}
	var slug string
	if err := tx.QueryRowContext(ctx, "SELECT slug FROM contests WHERE id = ?", contestID).Scan(&slug); err != nil {
		return "", ContestEntry{}, err
	}
	return contestTarget(slug), list[0], nil
}

// SetEntryDisqualified takes an entry out of the draw, or puts it back. A
// disqualified winner loses the win and the shipping link with it.
func (s *Store) SetEntryDisqualified(ctx context.Context, contestID, entryID int64, disqualified bool, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, e, err := contestEntryTarget(ctx, tx, contestID, entryID)
		if err != nil {
			return err
		}
		if (e.DisqualifiedAt != nil) == disqualified {
			return nil
		}
		if disqualified {
			_, err = tx.ExecContext(ctx, `UPDATE contest_entries SET disqualified_at = ?, won_at = NULL, notified_at = NULL,
				ship_token_hash = NULL, address = NULL, address_at = NULL WHERE id = ?`, stamp(now), entryID)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE contest_entries SET disqualified_at = NULL WHERE id = ?", entryID)
		}
		if err != nil {
			return err
		}
		action := "contest.entry_requalified"
		if disqualified {
			action = "contest.entry_disqualified"
		}
		return audit(ctx, tx, by, action, target, map[string]any{"entry": entryID, "wasWinner": e.WonAt != nil})
	})
}

// randomIndex is crypto/rand's uniform pick from [0, n).
var randomIndex = func(n int) (int, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

// DrawWinners draws, once a contest has ended, as many winners as it still
// lacks from its valid entries that haven't won. The audit entry names the
// drawn entries by id, never by email.
func (s *Store) DrawWinners(ctx context.Context, contestID int64, by *int64, now time.Time) ([]int64, error) {
	var drawn []int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		drawn = nil
		c, err := oneContest(ctx, tx, "WHERE c.id = ?", contestID)
		if err != nil {
			return err
		}
		if stamp(now) < c.EndsAt {
			return ErrContestNotEnded
		}
		entries, err := scanEntries(ctx, tx, "WHERE contest_id = ?", contestID)
		if err != nil {
			return err
		}
		var pool []int64
		winners := 0
		for _, e := range entries {
			switch {
			case e.WonAt != nil:
				winners++
			case e.Valid(c):
				pool = append(pool, e.ID)
			}
		}
		need := c.Winners - winners
		if need <= 0 || len(pool) == 0 {
			return ErrNoEntriesToDraw
		}
		poolSize := len(pool)
		for range min(need, len(pool)) {
			i, err := randomIndex(len(pool))
			if err != nil {
				return err
			}
			drawn = append(drawn, pool[i])
			pool[i] = pool[len(pool)-1]
			pool = pool[:len(pool)-1]
		}
		for _, id := range drawn {
			if _, err := tx.ExecContext(ctx, "UPDATE contest_entries SET won_at = ? WHERE id = ?", stamp(now), id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE contests SET drawn_at = coalesce(drawn_at, ?) WHERE id = ?", stamp(now), contestID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.draw", contestTarget(c.Slug), map[string]any{"entries": drawn, "pool": poolSize})
	})
	return drawn, err
}

type WinnerLink struct {
	EntryID int64
	Name    string
	Email   string
	Token   string
}

// NotifyWinners gives each winner without a shipped prize a new shipping
// link; an older link stops working. It returns the links, which aren't stored.
func (s *Store) NotifyWinners(ctx context.Context, contestID int64, by *int64, now time.Time) ([]WinnerLink, error) {
	var links []WinnerLink
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		links = nil
		c, err := oneContest(ctx, tx, "WHERE c.id = ?", contestID)
		if err != nil {
			return err
		}
		entries, err := scanEntries(ctx, tx, "WHERE contest_id = ? AND won_at IS NOT NULL AND shipped_at IS NULL", contestID)
		if err != nil {
			return err
		}
		ids := []int64{}
		for _, e := range entries {
			token, hash := auth.NewToken()
			if _, err := tx.ExecContext(ctx, "UPDATE contest_entries SET ship_token_hash = ?, notified_at = ? WHERE id = ?", hash, stamp(now), e.ID); err != nil {
				return err
			}
			links = append(links, WinnerLink{e.ID, e.Name, e.Email, token})
			ids = append(ids, e.ID)
		}
		if len(ids) == 0 {
			return ErrNoOneToNotify
		}
		return audit(ctx, tx, by, "contest.notify", contestTarget(c.Slug), map[string]any{"entries": ids})
	})
	return links, err
}

type ShippingEntry struct {
	EntryID      int64
	Name         string
	ContestTitle string
	Prize        *string
	AddressAt    *string
	Address      []byte
}

func shippingByToken(ctx context.Context, q querier, token string) (ShippingEntry, error) {
	var e ShippingEntry
	err := q.QueryRowContext(ctx, `SELECT e.id, e.name, c.title, c.prize, e.address_at, e.address FROM contest_entries e
		JOIN contests c ON c.id = e.contest_id
		WHERE e.ship_token_hash = ? AND e.won_at IS NOT NULL AND e.shipped_at IS NULL`, auth.HashToken(token)).
		Scan(&e.EntryID, &e.Name, &e.ContestTitle, &e.Prize, &e.AddressAt, &e.Address)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNoShipToken
	}
	return e, err
}

func (s *Store) ShippingByToken(ctx context.Context, token string) (ShippingEntry, error) {
	return shippingByToken(ctx, s.db, token)
}

// SaveShipping stores the winner's sealed address; seal gets the entry id
// for its additional data.
func (s *Store) SaveShipping(ctx context.Context, token string, seal func(entryID int64) []byte, now time.Time) (ShippingEntry, error) {
	var e ShippingEntry
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var err error
		if e, err = shippingByToken(ctx, tx, token); err != nil {
			return err
		}
		e.Address = seal(e.EntryID)
		at := stamp(now)
		e.AddressAt = &at
		_, err = tx.ExecContext(ctx, "UPDATE contest_entries SET address = ?, address_at = ? WHERE id = ?", e.Address, at, e.EntryID)
		return err
	})
	return e, err
}

// RevealContestAddress gives an admin a winner's sealed address and records that they looked.
func (s *Store) RevealContestAddress(ctx context.Context, contestID, entryID int64, by *int64) ([]byte, error) {
	var sealed []byte
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, _, err := contestEntryTarget(ctx, tx, contestID, entryID)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, "SELECT address FROM contest_entries WHERE id = ? AND address IS NOT NULL", entryID).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoContestAddress
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.address_viewed", target, map[string]any{"entry": entryID})
	})
	return sealed, err
}

// ShipContestPrize marks a winner's prize as sent and deletes the address and link.
func (s *Store) ShipContestPrize(ctx context.Context, contestID, entryID int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		target, e, err := contestEntryTarget(ctx, tx, contestID, entryID)
		if err != nil {
			return err
		}
		if e.WonAt == nil {
			return ErrNotWinner
		}
		if _, err := tx.ExecContext(ctx, `UPDATE contest_entries SET address = NULL, ship_token_hash = NULL, shipped_at = ?
			WHERE id = ?`, stamp(now), entryID); err != nil {
			return err
		}
		return audit(ctx, tx, by, "contest.shipped", target, map[string]any{"entry": entryID})
	})
}

// PurgeContestData deletes the entries of contests that ended
// ContestEntryDays ago, keeping winners still waiting for their prize up to
// ContestWinnerDays. It returns how many entries went.
func (s *Store) PurgeContestData(ctx context.Context, now time.Time) (int64, error) {
	var n int64
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM contest_entries WHERE contest_id IN (SELECT id FROM contests WHERE ends_at < ?)
			AND (won_at IS NULL OR shipped_at IS NOT NULL OR contest_id IN (SELECT id FROM contests WHERE ends_at < ?))`,
			stamp(now.AddDate(0, 0, -ContestEntryDays)), stamp(now.AddDate(0, 0, -ContestWinnerDays)))
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return n, err
}

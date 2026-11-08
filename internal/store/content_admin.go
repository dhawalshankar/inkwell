package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"unicode/utf8"
)

var (
	ErrNoPage        = errors.New("no such page")
	ErrNoNews        = errors.New("no such news post")
	ErrNewsSlugTaken = errors.New("another news post has this slug")
)

// PageAdmin is a static page as the admin lists it; Body is only filled by PageAdmin.
type PageAdmin struct {
	Slug      string
	Title     string
	Body      string
	BodyLen   int
	UpdatedAt *string
	UpdatedBy *string
}

const pageAdminQuery = `
	SELECT p.slug, p.title, p.body, length(p.body), p.updated_at, a.name
	FROM pages p LEFT JOIN accounts a ON a.id = p.updated_by`

func scanPageAdmin(row interface{ Scan(...any) error }) (PageAdmin, error) {
	var p PageAdmin
	err := row.Scan(&p.Slug, &p.Title, &p.Body, &p.BodyLen, &p.UpdatedAt, &p.UpdatedBy)
	return p, err
}

func (s *Store) PagesAdmin(ctx context.Context) ([]PageAdmin, error) {
	rows, err := s.db.QueryContext(ctx, pageAdminQuery+" ORDER BY p.rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PageAdmin{}
	for rows.Next() {
		p, err := scanPageAdmin(rows)
		if err != nil {
			return nil, err
		}
		p.Body = ""
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) PageAdmin(ctx context.Context, slug string) (PageAdmin, error) {
	p, err := scanPageAdmin(s.db.QueryRowContext(ctx, pageAdminQuery+" WHERE p.slug = ?", slug))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNoPage
	}
	return p, err
}

// UpdatePage sets a page's title and body. The audit entry says only that the
// body changed and how long it is now, not the text.
func (s *Store) UpdatePage(ctx context.Context, slug, title, body string, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var oldTitle, oldBody string
		err := tx.QueryRowContext(ctx, "SELECT title, body FROM pages WHERE slug = ?", slug).Scan(&oldTitle, &oldBody)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoPage
		}
		if err != nil {
			return err
		}
		if oldTitle == title && oldBody == body {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pages SET title = ?, body = ?, updated_by = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE slug = ?`, title, body, by, slug); err != nil {
			return err
		}
		detail := map[string]any{}
		if oldTitle != title {
			detail["title"] = map[string]any{"from": oldTitle, "to": title}
		}
		if oldBody != body {
			detail["body"] = map[string]any{"changed": true, "length": utf8.RuneCountInString(body)}
		}
		return audit(ctx, tx, by, "page.update", slug, detail)
	})
}

// NewsSettings is what an admin sets on a news post. PublishedAt is RFC 3339
// in UTC; nil is a draft, a time in the future a scheduled post.
type NewsSettings struct {
	Slug        string
	Title       string
	Body        string
	SeasonID    *int64
	PublishedAt *string
	Pinned      bool
}

type NewsAdmin struct {
	ID int64
	NewsSettings
	CreatedAt string
	UpdatedAt *string
	Imported  bool
}

const newsAdminQuery = `
	SELECT id, slug, title, body, season_id, published_at, pinned, created_at, updated_at, source_id IS NOT NULL
	FROM news`

func scanNewsAdmin(row interface{ Scan(...any) error }) (NewsAdmin, error) {
	var n NewsAdmin
	err := row.Scan(&n.ID, &n.Slug, &n.Title, &n.Body, &n.SeasonID, &n.PublishedAt, &n.Pinned, &n.CreatedAt, &n.UpdatedAt, &n.Imported)
	return n, err
}

// NewsAdmin lists every post, drafts and scheduled ones included, newest first.
func (s *Store) NewsAdmin(ctx context.Context) ([]NewsAdmin, error) {
	rows, err := s.db.QueryContext(ctx, newsAdminQuery+" ORDER BY coalesce(published_at, created_at) DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsAdmin{}
	for rows.Next() {
		n, err := scanNewsAdmin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) NewsPostAdmin(ctx context.Context, id int64) (NewsAdmin, error) {
	n, err := scanNewsAdmin(s.db.QueryRowContext(ctx, newsAdminQuery+" WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNoNews
	}
	return n, err
}

func checkNews(ctx context.Context, tx *sql.Tx, n NewsSettings, except int64) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM news WHERE slug = ? AND id <> ?)", n.Slug, except).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrNewsSlugTaken
	}
	if n.SeasonID != nil {
		_, err := seasonName(ctx, tx, *n.SeasonID)
		return err
	}
	return nil
}

func dash(p *string) string {
	if p == nil {
		return "–"
	}
	return *p
}

func auditNews(n NewsSettings) map[string]any {
	season := "–"
	if n.SeasonID != nil {
		season = strconv.FormatInt(*n.SeasonID, 10)
	}
	return map[string]any{"slug": n.Slug, "title": n.Title, "season": season, "publishedAt": dash(n.PublishedAt), "pinned": n.Pinned}
}

func (s *Store) CreateNews(ctx context.Context, n NewsSettings, by *int64) (int64, error) {
	var id int64
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := checkNews(ctx, tx, n, 0); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO news (slug, title, body, season_id, published_at, pinned) VALUES (?, ?, ?, ?, ?, ?)",
			n.Slug, n.Title, n.Body, n.SeasonID, n.PublishedAt, n.Pinned)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		detail := auditNews(n)
		detail["bodyLength"] = utf8.RuneCountInString(n.Body)
		return audit(ctx, tx, by, "news.create", n.Title, detail)
	})
	return id, err
}

// UpdateNews replaces a post's settings. The audit entry keeps only what
// changed, and for the body only that it did and its length.
func (s *Store) UpdateNews(ctx context.Context, id int64, n NewsSettings, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		old, err := scanNewsAdmin(tx.QueryRowContext(ctx, newsAdminQuery+" WHERE id = ?", id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoNews
		}
		if err != nil {
			return err
		}
		if err := checkNews(ctx, tx, n, id); err != nil {
			return err
		}
		detail := changed(auditNews(old.NewsSettings), auditNews(n))
		if old.Body != n.Body {
			detail["from"].(map[string]any)["bodyLength"] = utf8.RuneCountInString(old.Body)
			detail["to"].(map[string]any)["bodyLength"] = utf8.RuneCountInString(n.Body)
		}
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE news SET slug = ?, title = ?, body = ?, season_id = ?, published_at = ?, pinned = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
			n.Slug, n.Title, n.Body, n.SeasonID, n.PublishedAt, n.Pinned, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "news.update", n.Title, detail)
	})
}

func (s *Store) DeleteNews(ctx context.Context, id int64, by *int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var title string
		err := tx.QueryRowContext(ctx, "SELECT title FROM news WHERE id = ?", id).Scan(&title)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoNews
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM news WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "news.delete", title, nil)
	})
}

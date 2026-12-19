package sanitize

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"

	"inkwell/internal/decks"
)

// plainSeasonName is a season name with nothing in it but a number and
// years; anything else (a sponsor, a dedication) is replaced.
var plainSeasonName = regexp.MustCompile(`^(Saison|Season|Spielzeit) [0-9]{1,4}( [0-9]{4}([/-][0-9]{2,4})?)?$`)

func (m *mapping) applyPrivacy(r rule, rowID int64, v any) (any, error) {
	switch r {
	case seasonName:
		if s, ok := text(v); ok && plainSeasonName.MatchString(s) {
			return s, nil
		}
		return fmt.Sprintf("Saison %d", rowID), nil
	case categoryName:
		if s, ok := text(v); ok && m.defaultCategories[s] {
			return s, nil
		}
		return fmt.Sprintf("Kategorie %d", rowID), nil
	case decklist:
		return canonicalDecklist(v)
	}
	return nil, fmt.Errorf("no privacy rule %d", r)
}

func text(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case []byte:
		return string(v), true
	}
	return "", false
}

// canonicalDecklist rewrites a list as its card lines only ("4 Name"), so
// comments, section headers and notes in it never reach the export. The
// card counts the app reads from it stay the same.
func canonicalDecklist(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	s, ok := text(v)
	if !ok {
		return nil, fmt.Errorf("decklist %T isn't text", v)
	}
	l := decks.Parse(s)
	lines := make([]string, len(l.Lines))
	for i, line := range l.Lines {
		lines[i] = fmt.Sprintf("%d %s", line.Count, line.Name)
	}
	return strings.Join(lines, "\n"), nil
}

func categoryNames(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	names, err := stringList(ctx, db, "SELECT name FROM warning_categories")
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out, nil
}

func stringList(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

var decklistTables = []string{"deck_submissions", "t_decks"}

// checkDecklists fails a decklist line that names no known card. A line
// like "1 Vorname Nachname" parses as a card, so only real card names pass.
// Without card data the names can't be told apart, so any card line fails
// the check; lists without card lines need no card data.
func checkDecklists(ctx context.Context, in verifyInput, r *Report) error {
	c := &checker{name: "decklists card-only"}
	keys, err := stringList(ctx, in.dst, "SELECT DISTINCT match_key FROM cards")
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(keys))
	for _, k := range keys {
		known[k] = true
	}
	lists, lines := 0, 0
	for _, table := range decklistTables {
		rows, err := in.dst.QueryContext(ctx, fmt.Sprintf("SELECT id, list FROM %q WHERE list IS NOT NULL ORDER BY id", table))
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var list string
			if err := rows.Scan(&id, &list); err != nil {
				rows.Close()
				return err
			}
			lists++
			parsed := decks.Parse(list)
			if len(parsed.Skipped) > 0 {
				c.fail("%s %d: %d lines aren't card lines", table, id, len(parsed.Skipped))
			}
			for i, line := range parsed.Lines {
				lines++
				if len(known) > 0 && !known[line.Key] {
					c.fail("%s %d: card line %d names no known card", table, id, i+1)
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	detail := fmt.Sprintf("%d lists, %d card lines checked against %d card names", lists, lines, len(known))
	if len(known) == 0 && lines > 0 {
		c.fail("%d card lines can't be checked: no card data", lines)
		detail = fmt.Sprintf("%d lists, %d card lines NOT checked: no card data, sync cards and export again", lists, lines)
	}
	r.Checks = append(r.Checks, c.result(detail))
	return nil
}

// apiLogMu serializes the redirect of the standard logger, which the API
// writes its errors to, with request paths that hold the source's slugs.
var apiLogMu sync.Mutex

type lineCounter struct{ lines int }

func (c *lineCounter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' {
			c.lines++
		}
	}
	return len(p), nil
}

// withholdLog runs fn with the standard logger discarded and returns how
// many lines it would have written.
func withholdLog(fn func()) int {
	apiLogMu.Lock()
	defer apiLogMu.Unlock()
	prev := log.Writer()
	c := &lineCounter{}
	log.SetOutput(c)
	defer log.SetOutput(prev)
	fn()
	return c.lines
}

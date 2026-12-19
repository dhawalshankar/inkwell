package sanitize

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"inkwell/internal/api"
	"inkwell/internal/store"
)

// sensitive lists where the source keeps identifying values. Their values
// become leak terms that must not appear anywhere in the export or its API.
// Single words of a name aren't terms: team names share them with ink and
// card names, so they would flag every decklist.
var sensitive = []struct{ table, column string }{
	{"teams", "name"}, {"teams", "slug"}, {"teams", "short"}, {"teams", "discord"},
	{"teams", "homepage"}, {"teams", "instagram"}, {"teams", "twitch"},
	{"teams", "youtube"}, {"teams", "twitter_x"},
	{"players", "name"}, {"players", "slug"}, {"players", "nickname"}, {"players", "discord"},
	{"player_aliases", "alias"}, {"player_aliases", "slug"},
	{"accounts", "email"}, {"accounts", "name"},
	{"streamers", "name"}, {"streamers", "slug"}, {"streamers", "twitch"},
	{"streamers", "youtube"}, {"streamers", "instagram"}, {"streamers", "twitter_x"},
	{"streamers", "facebook"}, {"streamers", "stream_url"}, {"streamers", "discord"},
	{"streamer_twitch", "login"}, {"twitch_channels", "login"},
	{"streams", "co_streamer"},
	{"matches", "stream_url"}, {"matches", "vod_url"},
	{"community_players", "name"}, {"set_champs_top8", "player_name"}, {"set_champs_top8", "gamertag"},
	{"quali_registrations", "team_name"}, {"quali_registrations", "email"},
	{"quali_registrations", "manager_name"}, {"quali_registrations", "discord"},
	{"contact_messages", "name"}, {"contact_messages", "email"},
	{"recruit_applications", "name"}, {"recruit_applications", "email"},
	{"recruit_applications", "discord"},
	{"contest_entries", "name"}, {"contest_entries", "email"},
	{"judge_tests", "name"}, {"judge_tests", "email"},
	{"team_staff", "display_name"},
}

// cardVocabulary holds public card text. A real value that is nothing but a
// card name (a player called "Stitch") can't be told apart from a decklist,
// so it isn't a leak term. Decklists themselves don't count: people type them.
var cardVocabulary = []struct{ table, column string }{
	{"cards", "name"}, {"cards", "version"}, {"sets", "name"},
}

const minTermRunes = 4

type term struct {
	text  string
	class string // "table.column", never the value
}

// leakTerms collects the source's identifying values, lowercased and trimmed
// to letters and digits at both ends; for links also their last path segment.
func leakTerms(ctx context.Context, src *sql.DB) ([]term, error) {
	vocab := map[string]bool{}
	var vocabTexts []string
	for _, v := range cardVocabulary {
		vals, err := distinct(ctx, src, v.table, v.column)
		if err != nil {
			return nil, err
		}
		vocabTexts = append(vocabTexts, vals...)
	}
	seen := map[string]bool{}
	var out []term
	for _, s := range sensitive {
		vals, err := distinct(ctx, src, s.table, s.column)
		if err != nil {
			return nil, err
		}
		for _, v := range vals {
			for _, t := range termVariants(v) {
				if seen[t] {
					continue
				}
				seen[t] = true
				out = append(out, term{text: t, class: s.table + "." + s.column})
			}
		}
	}
	idx := newMatcher(out)
	for _, text := range vocabTexts {
		for _, i := range idx.find(normalize(text)) {
			if isWholeLine(text, out[i].text) {
				vocab[out[i].text] = true
			}
		}
	}
	kept := out[:0]
	for _, t := range out {
		if !vocab[t.text] {
			kept = append(kept, t)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].text < kept[j].text })
	return kept, nil
}

// isWholeLine is whether term makes up a card name in text: all of a line,
// or a line's "name - version" part, apart from a leading count.
func isWholeLine(text, term string) bool {
	for _, line := range strings.Split(normalizeLines(text), "\n") {
		line = strings.TrimLeftFunc(line, func(r rune) bool { return unicode.IsDigit(r) || unicode.IsSpace(r) })
		for _, part := range append([]string{line}, strings.Split(line, " - ")...) {
			if trimTerm(part) == term {
				return true
			}
		}
	}
	return false
}

func termVariants(v string) []string {
	var out []string
	add := func(s string) {
		s = trimTerm(normalize(s))
		if utf8.RuneCountInString(s) >= minTermRunes && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) >= 0 {
			out = append(out, s)
		}
	}
	add(v)
	if u, err := url.Parse(strings.TrimSpace(v)); err == nil && u.Host != "" {
		if base := path.Base(strings.TrimRight(u.Path, "/")); base != "." && base != "/" {
			add(base)
		} else {
			// A homepage's identity is its host.
			add(strings.TrimPrefix(strings.ToLower(u.Host), "www."))
		}
	}
	return out
}

// normalize lowercases and turns every run of white space (no-break spaces
// from imported HTML included) into one space, for terms and scanned text alike.
func normalize(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), unicode.IsSpace), " ")
}

func normalizeLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = normalize(l)
	}
	return strings.Join(lines, "\n")
}

func trimTerm(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return !isWordRune(r) })
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func distinct(ctx context.Context, db *sql.DB, table, column string) ([]string, error) {
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)", table, column).
		Scan(&exists); err != nil || !exists {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT DISTINCT CAST(%q AS TEXT) FROM %q WHERE %q IS NOT NULL`, column, table, column))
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

// matcher finds terms as whole words: a match must start and end at a
// boundary between a letter or digit and anything else.
type matcher struct {
	terms   []term
	byFirst map[string][]int
}

func newMatcher(terms []term) *matcher {
	m := &matcher{terms: terms, byFirst: map[string][]int{}}
	for i, t := range terms {
		first := strings.FieldsFunc(t.text, func(r rune) bool { return !isWordRune(r) })[0]
		m.byFirst[first] = append(m.byFirst[first], i)
	}
	return m
}

// find returns the indexes of the terms in normalized text.
func (m *matcher) find(text string) []int {
	var hits []int
	found := map[int]bool{}
	start := -1
	for i, r := range text + " " {
		if isWordRune(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			for _, ti := range m.byFirst[text[start:i]] {
				t := m.terms[ti].text
				if found[ti] || !strings.HasPrefix(text[start:], t) {
					continue
				}
				if end := start + len(t); end < len(text) {
					if next, _ := utf8.DecodeRuneInString(text[end:]); isWordRune(next) {
						continue
					}
				}
				found[ti] = true
				hits = append(hits, ti)
			}
			start = -1
		}
	}
	return hits
}

func containsAnyWord(s string, terms []string) bool {
	list := make([]term, 0, len(terms))
	for _, t := range terms {
		if t = trimTerm(t); t != "" {
			list = append(list, term{text: t})
		}
	}
	return len(list) > 0 && len(newMatcher(list).find(normalize(s))) > 0
}

// leakFinder counts hits per term class and place, never keeping a value.
type leakFinder struct {
	m     *matcher
	hits  map[string]int
	onHit func(term int)
}

func newLeakFinder(terms []term) *leakFinder {
	return &leakFinder{m: newMatcher(terms), hits: map[string]int{}}
}

func (f *leakFinder) scan(where, text string) {
	for _, i := range f.m.find(normalize(text)) {
		f.hits[f.m.terms[i].class+" in "+where]++
		if f.onHit != nil {
			f.onHit(i)
		}
	}
}

// scanJSON scans every string and key of a JSON document, so escapes like
// \u0026 can't hide a term; anything else is scanned as text.
func (f *leakFinder) scanJSON(where string, body []byte) {
	var v any
	if json.Unmarshal(body, &v) != nil {
		f.scan(where, string(body))
		return
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			f.scan(where, v)
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			for k, x := range v {
				f.scan(where, k)
				walk(x)
			}
		}
	}
	walk(v)
}

func (f *leakFinder) report() []string {
	out := make([]string, 0, len(f.hits))
	for k, n := range f.hits {
		out = append(out, fmt.Sprintf("%s (%d)", k, n))
	}
	sort.Strings(out)
	return out
}

// scanDatabase scans every text value of every table in db.
func (f *leakFinder) scanDatabase(ctx context.Context, db *sql.DB) error {
	schema, err := readSchema(ctx, db)
	if err != nil {
		return err
	}
	tables := make([]string, 0, len(schema))
	for t := range schema {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	for _, t := range tables {
		for _, c := range schema[t] {
			vals, err := distinct(ctx, db, t, c)
			if err != nil {
				return err
			}
			for _, v := range vals {
				f.scan("db "+t+"."+c, v)
			}
		}
	}
	return nil
}

// appVocabulary drops the terms an empty database already shows: words that
// come from the code (the site's name, default pages), not from the league.
func appVocabulary(ctx context.Context, workDir string, terms []term) ([]term, int, error) {
	path := filepath.Join(workDir, "empty.db")
	st, err := store.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer st.Close()
	db, err := sql.Open("sqlite", dsn(path, ""))
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	f := newLeakFinder(terms)
	found := map[int]bool{}
	f.onHit = func(i int) { found[i] = true }
	if err := f.scanDatabase(ctx, db); err != nil {
		return nil, 0, err
	}
	a := api.New(st, "https://staging.invalid")
	defer a.Close()
	for _, p := range globalEndpoints {
		f.scanJSON("", get(ctx, a, p).Body.Bytes())
	}
	kept := make([]term, 0, len(terms))
	for i, t := range terms {
		if !found[i] {
			kept = append(kept, t)
		}
	}
	return kept, len(found), nil
}

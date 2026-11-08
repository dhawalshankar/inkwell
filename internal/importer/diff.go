package importer

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Diff is what an import changed, table by table.
type Diff struct {
	Tables []TableDiff
	Games  GamesDiff
	Files  FilesDiff
	// The plan's, then Apply's own.
	Warnings []string
}

// TableDiff compares a table before and after the import. A row the plan
// doesn't have is stale: kept, only reported, and its label says if an admin
// edited it. A kept row is one the plan has
// but the import didn't write; it isn't counted as unchanged.
type TableDiff struct {
	Table     string
	Added     []RowChange
	Changed   []RowChange
	Removed   []RowChange
	Unchanged int
	Stale     []RowChange
	// The label says why, e.g. "(admin edit)".
	Kept []RowChange
}

type RowChange struct {
	Key   string
	Label string
	// Only for a changed row.
	Columns []ColumnChange
}

type ColumnChange struct {
	Column   string
	Old, New string
}

// GamesDiff covers the pairings and games of the imported matches, which are
// replaced as a whole: Matches lists those whose tables came out different.
type GamesDiff struct {
	Matches []string
	Added   int
	Removed int
}

type FilesDiff struct {
	New      []string
	Existing int
}

// Empty is a diff that changed no row.
func (d *Diff) Empty() bool {
	for _, t := range d.Tables {
		if len(t.Added)+len(t.Changed)+len(t.Removed) > 0 {
			return false
		}
	}
	return len(d.Games.Matches) == 0
}

const (
	diffColumn = 15
	maxListed  = 20
)

func (d *Diff) String() string {
	var b strings.Builder
	head := func(name, format string, args ...any) {
		fmt.Fprintf(&b, "%-*s%s\n", diffColumn, name, fmt.Sprintf(format, args...))
	}
	for _, t := range d.Tables {
		removed := ""
		if len(t.Removed) > 0 {
			removed = fmt.Sprintf(" −%d", len(t.Removed))
		}
		kept := ""
		if len(t.Kept) > 0 {
			kept = fmt.Sprintf(" kept %d", len(t.Kept))
		}
		head(t.Table, "+%d ~%d =%d%s stale %d%s", len(t.Added), len(t.Changed), t.Unchanged, removed, len(t.Stale), kept)
		listRows(&b, "+", t.Added, maxListed)
		listRows(&b, "~", t.Changed, -1)
		listRows(&b, "−", t.Removed, -1)
		listRows(&b, "stale", t.Stale, -1)
		listRows(&b, "kept", t.Kept, -1)
	}
	head("games", "replaced for %d matches (+%d −%d)", len(d.Games.Matches), d.Games.Added, d.Games.Removed)
	listLines(&b, "~", d.Games.Matches, maxListed)
	head("files", "%d new, %d already there", len(d.Files.New), d.Files.Existing)
	listLines(&b, "+", d.Files.New, maxListed)
	for i, w := range d.Warnings {
		name := ""
		if i == 0 {
			name = "warnings"
		}
		head(name, "%s", w)
	}
	return b.String()
}

func listRows(b *strings.Builder, mark string, rows []RowChange, limit int) {
	for i, r := range rows {
		if limit >= 0 && i == limit {
			fmt.Fprintf(b, "  … and %d more\n", len(rows)-limit)
			return
		}
		text := r.Label
		if len(r.Columns) > 0 {
			parts := make([]string, len(r.Columns))
			for j, c := range r.Columns {
				parts[j] = fmt.Sprintf("%s %s→%s", c.Column, shorten(c.Old), shorten(c.New))
			}
			text = strings.Join(parts, ", ")
		}
		fmt.Fprintf(b, "  %s %s  %s\n", mark, r.Key, text)
	}
}

func listLines(b *strings.Builder, mark string, lines []string, limit int) {
	for i, l := range lines {
		if i == limit {
			fmt.Fprintf(b, "  … and %d more\n", len(lines)-limit)
			return
		}
		fmt.Fprintf(b, "  %s %s\n", mark, l)
	}
}

func shorten(v string) string {
	const max = 40
	if i := strings.IndexByte(v, '\n'); i >= 0 {
		return fmt.Sprintf("(%d lines)", strings.Count(v, "\n")+1)
	}
	if r := []rune(v); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return v
}

func sortRows(rows []RowChange) {
	slices.SortFunc(rows, func(a, b RowChange) int { return naturalCompare(a.Key, b.Key) })
}

// naturalCompare orders runs of digits by value, so match:9 comes before match:10.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digitPrefix(a), digitPrefix(b)
		if da != "" && db != "" {
			na, _ := strconv.ParseUint(da, 10, 64)
			nb, _ := strconv.ParseUint(db, 10, 64)
			if c := cmp.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func digitPrefix(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' })
	if i < 0 {
		return s
	}
	return s[:i]
}

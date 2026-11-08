package store

import (
	"cmp"
	"context"
	"database/sql"
	"maps"
	"slices"
	"time"
)

// OtherPaths is where a day's views go once it has its maximum of paths.
const OtherPaths = "(andere)"

// PageViewDays is how many days page view counts are kept.
const PageViewDays = 400

type DayViews struct {
	Day   string
	Count int
}

type PathViews struct {
	Path  string
	Count int
}

// AddPageViews adds counts (day → path → views) to the stored ones. A day
// gets at most maxPaths paths of its own, the most viewed first; the rest
// are added to OtherPaths.
func (s *Store) AddPageViews(ctx context.Context, counts map[string]map[string]int, maxPaths int) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		for day, paths := range counts {
			var stored int
			err := tx.QueryRowContext(ctx, "SELECT count(*) FROM page_views WHERE day = ? AND path <> ?", day, OtherPaths).Scan(&stored)
			if err != nil {
				return err
			}
			order := slices.SortedFunc(maps.Keys(paths), func(a, b string) int {
				return cmp.Or(paths[b]-paths[a], cmp.Compare(a, b))
			})
			for _, path := range order {
				n := paths[path]
				if n <= 0 {
					continue
				}
				var known bool
				err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM page_views WHERE day = ? AND path = ?)", day, path).Scan(&known)
				if err != nil {
					return err
				}
				if !known && path != OtherPaths {
					if stored >= maxPaths {
						path = OtherPaths
					} else {
						stored++
					}
				}
				_, err = tx.ExecContext(ctx, `INSERT INTO page_views (day, path, count) VALUES (?, ?, ?)
					ON CONFLICT (day, path) DO UPDATE SET count = count + excluded.count`, day, path, n)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// PageViewsByDay is the views of each day from from to to (YYYY-MM-DD,
// inclusive) that has any.
func (s *Store) PageViewsByDay(ctx context.Context, from, to string) ([]DayViews, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, sum(count) FROM page_views WHERE day BETWEEN ? AND ?
		GROUP BY day ORDER BY day`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayViews{}
	for rows.Next() {
		var d DayViews
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// TopPaths is the limit most viewed paths from from to to, most viewed first.
func (s *Store) TopPaths(ctx context.Context, from, to string, limit int) ([]PathViews, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, sum(count) AS n FROM page_views WHERE day BETWEEN ? AND ?
		GROUP BY path ORDER BY n DESC, path LIMIT ?`, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PathViews{}
	for rows.Next() {
		var p PathViews
		if err := rows.Scan(&p.Path, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PrunePageViews deletes the days more than PageViewDays before now.
func (s *Store) PrunePageViews(ctx context.Context, now time.Time) (int64, error) {
	var n int64
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM page_views WHERE day < ?", now.AddDate(0, 0, -PageViewDays).Format(time.DateOnly))
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return n, err
}

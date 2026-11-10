package store

import "context"

// StoredFiles is every file path a row refers to (team and sponsor logos, player and streamer photos),
// relative to the data directory.
func (s *Store) StoredFiles(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT logo_path FROM teams WHERE logo_path IS NOT NULL
		UNION SELECT image_path FROM players WHERE image_path IS NOT NULL
		UNION SELECT photo_path FROM streamers WHERE photo_path IS NOT NULL
		UNION SELECT logo_path FROM sponsors WHERE logo_path IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

-- ELO per season (/ranking). The original's rules, replayed against its Saison 3:
-- every season starts everyone at start_elo, and each game moves both ratings by
-- k_factor * (score - expected), a drawn overtime game scoring half.
ALTER TABLE seasons ADD COLUMN start_elo INTEGER NOT NULL DEFAULT 1200 CHECK (start_elo > 0);
ALTER TABLE seasons ADD COLUMN k_factor INTEGER NOT NULL DEFAULT 32 CHECK (k_factor > 0);
-- Playoff and relegation games count too.
ALTER TABLE seasons ADD COLUMN elo_includes_playoffs INTEGER NOT NULL DEFAULT 1;
-- Prizes for the top places as a JSON array of amounts, e.g. '[25,15,10]'; NULL for none.
ALTER TABLE seasons ADD COLUMN elo_prizes TEXT CHECK (elo_prizes IS NULL OR json_type(elo_prizes) = 'array');

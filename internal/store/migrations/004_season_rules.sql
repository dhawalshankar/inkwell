-- The top N divisions play playoffs (Regelwerk §2.2); today both do.
ALTER TABLE seasons ADD COLUMN playoff_divisions INTEGER NOT NULL DEFAULT 2 CHECK (playoff_divisions >= 0);
-- Teams per division boundary that move directly; the next one plays relegation (§2.4):
-- 1 through the original's Saison 2, 2 from the end of Saison 3.
ALTER TABLE seasons ADD COLUMN direct_moves INTEGER NOT NULL DEFAULT 2 CHECK (direct_moves IN (1, 2));

-- The versioned competition format (season-4.md §2): 'legacy' is the Regelwerk
-- of Saison 2 and 3, 'dach2027' the Ligakonzept 2027, opt-in per season. Matches
-- (and so their live rooms) and tournaments pin the format their season had
-- when they were created, so changing a season later can't rewrite a played
-- match or replay. Rows inserted without a format take their season's.
ALTER TABLE seasons ADD COLUMN competition_format TEXT NOT NULL DEFAULT 'legacy'
    CHECK (competition_format IN ('legacy', 'dach2027'));

ALTER TABLE matches ADD COLUMN competition_format TEXT
    CHECK (competition_format IN ('legacy', 'dach2027'));
UPDATE matches SET competition_format = 'legacy';
CREATE TRIGGER matches_pin_format AFTER INSERT ON matches WHEN NEW.competition_format IS NULL
BEGIN
    UPDATE matches SET competition_format =
        coalesce((SELECT competition_format FROM seasons WHERE id = NEW.season_id), 'legacy')
    WHERE id = NEW.id;
END;

ALTER TABLE tournaments ADD COLUMN competition_format TEXT
    CHECK (competition_format IN ('legacy', 'dach2027'));
UPDATE tournaments SET competition_format = 'legacy';
CREATE TRIGGER tournaments_pin_format AFTER INSERT ON tournaments WHEN NEW.competition_format IS NULL
BEGIN
    UPDATE tournaments SET competition_format =
        coalesce((SELECT competition_format FROM seasons WHERE id = NEW.season_id), 'legacy')
    WHERE id = NEW.id;
END;

-- A matchday window's reporting deadline (Ligakonzept §3.1: the Sunday of its
-- first week) and the event weeks it was extended by, as a JSON array of
-- {"name", "from", "to"} (§3.2). NULL for seasons laid out by hand.
ALTER TABLE matchdays ADD COLUMN report_by TEXT;
ALTER TABLE matchdays ADD COLUMN extended_by TEXT
    CHECK (extended_by IS NULL OR json_type(extended_by) = 'array');

-- The dated events a season's calendar is laid out around: extension weeks
-- (DLCs, Easter), the makeup week, the finals and the preseason qualifier and
-- relegation. internal/calendar turns them into matchday windows.
CREATE TABLE season_events (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
    kind      TEXT NOT NULL CHECK (kind IN ('extension', 'makeup', 'finals', 'qualifier', 'relegation')),
    name      TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    date_from TEXT NOT NULL,
    date_to   TEXT NOT NULL CHECK (date_to >= date_from)
);
CREATE INDEX season_events_by_season ON season_events(season_id, date_from);

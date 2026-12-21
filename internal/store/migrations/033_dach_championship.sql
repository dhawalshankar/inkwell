-- The championship of a dach2027 season (Ligakonzept 2027 §6, season-4.md §5):
-- only Liga 1 plays it, #1 v #4 and #2 v #3 on the finals weekend's first day,
-- the winners on its second. Seeding freezes Liga 1's complete table after the
-- makeups; the final is drawn from the semis' confirmed results, whose
-- revisions it records. Migrations run by position and 032 is reserved, so
-- this must not ship before 032 exists.
CREATE TABLE dach_championships (
    season_id      INTEGER PRIMARY KEY REFERENCES seasons(id),
    -- Liga 1 as frozen: [{"rank", "teamId", "points", ...}], in table order.
    standings      TEXT NOT NULL CHECK (json_type(standings) = 'array'),
    semi1_id       INTEGER NOT NULL UNIQUE REFERENCES matches(id),
    semi2_id       INTEGER NOT NULL UNIQUE REFERENCES matches(id),
    -- Civil dates in Europe/Berlin the semis and the final are played on.
    semis_on       TEXT NOT NULL,
    final_on       TEXT NOT NULL CHECK (final_on > semis_on),
    frozen_at      TEXT NOT NULL,
    frozen_by      INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    final_id       INTEGER UNIQUE REFERENCES matches(id),
    semi1_revision INTEGER,
    semi2_revision INTEGER,
    advanced_at    TEXT,
    advanced_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    CHECK (semi1_id <> semi2_id),
    CHECK ((final_id IS NULL) = (advanced_at IS NULL)),
    CHECK ((final_id IS NULL) = (semi1_revision IS NULL)),
    CHECK ((final_id IS NULL) = (semi2_revision IS NULL))
);

-- One of each championship stage per dach2027 season, however it was created.
-- The format is pinned after the insert (matches_pin_format), which the index
-- checks too.
CREATE UNIQUE INDEX matches_dach_championship_stage ON matches(season_id, stage)
WHERE competition_format = 'dach2027' AND stage IN ('semi1', 'semi2', 'final');

-- §6 has no third place match.
CREATE TRIGGER matches_dach_no_third_insert AFTER INSERT ON matches
WHEN NEW.stage = 'third'
 AND coalesce(NEW.competition_format, (SELECT competition_format FROM seasons WHERE id = NEW.season_id)) = 'dach2027'
BEGIN
    SELECT RAISE(ABORT, 'a dach2027 season has no third place match');
END;

CREATE TRIGGER matches_dach_no_third_update AFTER UPDATE OF stage, competition_format ON matches
WHEN NEW.stage = 'third' AND NEW.competition_format = 'dach2027'
BEGIN
    SELECT RAISE(ABORT, 'a dach2027 season has no third place match');
END;

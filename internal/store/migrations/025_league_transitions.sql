-- The move of every team from one season into the next (season-4.md §2,
-- internal/league.PreviewTransition): the source season's regular-season
-- tables frozen once complete, the officially finalized qualifier ranking,
-- the two relegation ties' results and, once, the publication that enters
-- next season's divisions. One transition per source and per target season.
CREATE TABLE league_transitions (
    id                     INTEGER PRIMARY KEY,
    from_season_id         INTEGER NOT NULL UNIQUE REFERENCES seasons(id) ON DELETE CASCADE,
    to_season_id           INTEGER NOT NULL UNIQUE REFERENCES seasons(id) ON DELETE CASCADE
        CHECK (to_season_id <> from_season_id),
    kind                   TEXT NOT NULL CHECK (kind IN ('expansion_2027', 'regular')),
    -- {"division1": [...], "division2": [...]}, each row with the team's id.
    standings              TEXT NOT NULL CHECK (json_valid(standings)),
    frozen_at              TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    frozen_by              INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    qualifier_finalized_at TEXT,
    qualifier_finalized_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    published_at           TEXT,
    published_by           INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    -- league.TransitionResult as published.
    result                 TEXT CHECK (result IS NULL OR json_valid(result)),
    CHECK ((published_at IS NULL) = (result IS NULL)),
    CHECK (published_at IS NULL OR qualifier_finalized_at IS NOT NULL)
);

-- The qualifier's final ranking, entered by hand so it doesn't depend on the
-- tournament's format, which the council has yet to decide.
CREATE TABLE transition_qualifier_places (
    transition_id INTEGER NOT NULL REFERENCES league_transitions(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position >= 1),
    team_id       INTEGER NOT NULL REFERENCES teams(id),
    PRIMARY KEY (transition_id, position),
    UNIQUE (transition_id, team_id)
);

-- A relegation tie's totals, upper team first. A tie level on tables and games
-- is decided only by a league official's ruling, never automatically.
CREATE TABLE transition_ties (
    transition_id   INTEGER NOT NULL REFERENCES league_transitions(id) ON DELETE CASCADE,
    tie             TEXT NOT NULL CHECK (tie IN ('division1_division2', 'division2_qualifier')),
    tables_upper    INTEGER NOT NULL CHECK (tables_upper BETWEEN 0 AND 4),
    tables_lower    INTEGER NOT NULL CHECK (tables_lower BETWEEN 0 AND 4),
    games_upper     INTEGER NOT NULL CHECK (games_upper BETWEEN 0 AND 8),
    games_lower     INTEGER NOT NULL CHECK (games_lower BETWEEN 0 AND 8),
    no_show_team_id INTEGER REFERENCES teams(id),
    winner_team_id  INTEGER NOT NULL REFERENCES teams(id),
    ruling          TEXT CHECK (ruling IS NULL OR length(trim(ruling)) BETWEEN 1 AND 2000),
    recorded_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    recorded_by     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (transition_id, tie)
);

-- A published transition is history: nothing of it changes any more, and no
-- row of an unpublished one moves into it.
CREATE TRIGGER league_transitions_published_update BEFORE UPDATE ON league_transitions
WHEN OLD.published_at IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER league_transitions_published_delete BEFORE DELETE ON league_transitions
WHEN OLD.published_at IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_qualifier_places_published_insert BEFORE INSERT ON transition_qualifier_places
WHEN (SELECT published_at FROM league_transitions WHERE id = NEW.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_qualifier_places_published_delete BEFORE DELETE ON transition_qualifier_places
WHEN (SELECT published_at FROM league_transitions WHERE id = OLD.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_qualifier_places_published_update BEFORE UPDATE ON transition_qualifier_places
WHEN (SELECT published_at FROM league_transitions WHERE id = OLD.transition_id) IS NOT NULL
  OR (SELECT published_at FROM league_transitions WHERE id = NEW.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_ties_published_insert BEFORE INSERT ON transition_ties
WHEN (SELECT published_at FROM league_transitions WHERE id = NEW.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_ties_published_delete BEFORE DELETE ON transition_ties
WHEN (SELECT published_at FROM league_transitions WHERE id = OLD.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;
CREATE TRIGGER transition_ties_published_update BEFORE UPDATE ON transition_ties
WHEN (SELECT published_at FROM league_transitions WHERE id = OLD.transition_id) IS NOT NULL
  OR (SELECT published_at FROM league_transitions WHERE id = NEW.transition_id) IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'league transition already published');
END;

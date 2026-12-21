-- The dach2027 duels CreateTransitionFixture created for the relegation ties
-- into a season (season-4.md §2). They are played in that target season, so
-- its rosters and ratings apply; the link tells them apart from any other
-- relegation-stage match of the season, such as a rematch entered by hand.
-- Keyed by the target season rather than the transition, so a transition
-- discarded and frozen anew still finds a duel already played.
CREATE TABLE transition_fixtures (
    season_id  INTEGER NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
    tie        TEXT NOT NULL CHECK (tie IN ('division1_division2', 'division2_qualifier')),
    match_id   INTEGER NOT NULL UNIQUE REFERENCES matches(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (season_id, tie)
);

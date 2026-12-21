-- The target season entries CreateTransitionFixture made for a tie team that
-- had none (season-4.md §2). Only these may be removed again, and only once
-- no fixture, roster, staff or other row of the season uses them; an entry
-- that existed before the fixture is never removed. Publication makes the
-- entries history and drops the rows.
CREATE TABLE transition_fixture_entries (
    season_id  INTEGER NOT NULL,
    team_id    INTEGER NOT NULL,
    tie        TEXT NOT NULL CHECK (tie IN ('division1_division2', 'division2_qualifier')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (season_id, team_id),
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id) ON DELETE CASCADE
);

-- A fixture is a relegation duel of the season it is linked to, at its tie's
-- stage: the link can't point into another season, and the match can't move.
CREATE TRIGGER transition_fixtures_match_insert BEFORE INSERT ON transition_fixtures
WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND m.season_id = NEW.season_id
    AND m.competition_format = 'dach2027'
    AND m.stage = CASE NEW.tie WHEN 'division1_division2' THEN 'div1_relegation' ELSE 'qualifier_relegation' END)
BEGIN
    SELECT RAISE(ABORT, 'transition fixture must be a dach2027 relegation duel of its season and tie');
END;
CREATE TRIGGER transition_fixtures_match_update BEFORE UPDATE ON transition_fixtures
WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND m.season_id = NEW.season_id
    AND m.competition_format = 'dach2027'
    AND m.stage = CASE NEW.tie WHEN 'division1_division2' THEN 'div1_relegation' ELSE 'qualifier_relegation' END)
BEGIN
    SELECT RAISE(ABORT, 'transition fixture must be a dach2027 relegation duel of its season and tie');
END;
CREATE TRIGGER matches_transition_fixture_update BEFORE UPDATE OF season_id, stage, competition_format ON matches
WHEN EXISTS (SELECT 1 FROM transition_fixtures f WHERE f.match_id = OLD.id)
  AND (NEW.season_id IS NOT OLD.season_id OR NEW.stage IS NOT OLD.stage OR NEW.competition_format IS NOT OLD.competition_format)
BEGIN
    SELECT RAISE(ABORT, 'a transition fixture keeps its season, stage and format');
END;

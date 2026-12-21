-- The season whose ELO a dach2027 qualifier's individual Bo3s count toward,
-- kept apart from tournaments.season_id, which stays "the season whose
-- qualifier relegation the tournament decides" (016). The February 2027
-- qualifier decides Season 3's relegation and, under the provisional policy
-- in season-4.md, counts toward Season 4's ELO: season_id = 3,
-- rating_season_id = 4. NULL means the tournament is rated for no season;
-- legacy tournaments never are.
--
-- No ON DELETE action: a season can't be deleted while a qualifier is rated
-- toward it.
ALTER TABLE tournaments ADD COLUMN rating_season_id INTEGER REFERENCES seasons(id);
CREATE INDEX tournaments_by_rating_season ON tournaments(rating_season_id) WHERE rating_season_id IS NOT NULL;

-- Until now a dach2027 qualifier was rated for its season_id: keep that.
UPDATE tournaments SET rating_season_id = season_id
WHERE competition_format = 'dach2027' AND season_id IS NOT NULL
  AND (SELECT competition_format FROM seasons WHERE id = tournaments.season_id) = 'dach2027';

-- A tournament created in a dach2027 season, in its format, is rated for that
-- season unless it names another. Anything else needs an admin's assignment
-- (Store.SetTournamentRatingSeason).
CREATE TRIGGER tournaments_default_rating_season AFTER INSERT ON tournaments
WHEN NEW.rating_season_id IS NULL AND NEW.season_id IS NOT NULL
 AND (SELECT competition_format FROM seasons WHERE id = NEW.season_id) = 'dach2027'
 AND coalesce(NEW.competition_format, 'dach2027') = 'dach2027'
BEGIN
    UPDATE tournaments SET rating_season_id = NEW.season_id WHERE id = NEW.id;
END;

CREATE TRIGGER tournaments_rating_season_dach_insert BEFORE INSERT ON tournaments
WHEN NEW.rating_season_id IS NOT NULL AND (
    (SELECT competition_format FROM seasons WHERE id = NEW.rating_season_id) IS NOT 'dach2027'
    OR coalesce(NEW.competition_format, (SELECT competition_format FROM seasons WHERE id = NEW.season_id), 'legacy')
       IS NOT 'dach2027')
BEGIN
    SELECT RAISE(ABORT, 'a rated qualifier needs a dach2027 rating season and format');
END;

CREATE TRIGGER tournaments_rating_season_dach_update BEFORE UPDATE OF rating_season_id, competition_format ON tournaments
WHEN NEW.rating_season_id IS NOT NULL AND (
    (SELECT competition_format FROM seasons WHERE id = NEW.rating_season_id) IS NOT 'dach2027'
    OR coalesce(NEW.competition_format, (SELECT competition_format FROM seasons WHERE id = NEW.season_id), 'legacy')
       IS NOT 'dach2027')
BEGIN
    SELECT RAISE(ABORT, 'a rated qualifier needs a dach2027 rating season and format');
END;

-- Once a round was started, which season the Bo3s count toward and the format
-- they were captured under are fixed. The format's first pin (from NULL, by
-- tournaments_pin_format) is not a change.
CREATE TRIGGER tournaments_rating_season_locked BEFORE UPDATE OF rating_season_id, competition_format ON tournaments
WHEN (NEW.rating_season_id IS NOT OLD.rating_season_id
      OR (OLD.competition_format IS NOT NULL AND NEW.competition_format IS NOT OLD.competition_format))
 AND EXISTS (SELECT 1 FROM rounds WHERE tournament_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'the qualifier''s rating season is locked once play started');
END;

-- The sides of the pairing a submission was captured for, as the capture
-- checked the players against their rosters. Set by every capture from now on;
-- NULL in earlier rows, whose players are then judged by t_roster as it
-- stands. They must be the pairing's sides when entered, in its order.
ALTER TABLE qualifier_bo3_submissions ADD COLUMN participant_a INTEGER REFERENCES participants(id);
ALTER TABLE qualifier_bo3_submissions ADD COLUMN participant_b INTEGER REFERENCES participants(id);

CREATE TRIGGER qualifier_bo3_submissions_bind_sides BEFORE INSERT ON qualifier_bo3_submissions
WHEN (NEW.participant_a IS NULL) <> (NEW.participant_b IS NULL)
  OR (NEW.participant_a IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM t_pairings p WHERE p.id = NEW.pairing_id
          AND p.a_participant = NEW.participant_a AND p.b_participant = NEW.participant_b))
BEGIN
    SELECT RAISE(ABORT, 'a qualifier submission must name its pairing''s sides in order');
END;

-- The bound sides are never rewritten (entered_by may still be set NULL when
-- the account goes).
CREATE TRIGGER qualifier_bo3_submissions_sides_fixed BEFORE UPDATE OF participant_a, participant_b ON qualifier_bo3_submissions
WHEN NEW.participant_a IS NOT OLD.participant_a OR NEW.participant_b IS NOT OLD.participant_b
BEGIN
    SELECT RAISE(ABORT, 'a qualifier submission''s sides are never rewritten');
END;

-- A pairing with captured Bo3s keeps its sides: re-pairing or swapping them
-- would leave the captured players on the wrong teams.
CREATE TRIGGER t_pairings_sides_fixed_after_capture BEFORE UPDATE OF a_participant, b_participant ON t_pairings
WHEN (NEW.a_participant IS NOT OLD.a_participant OR NEW.b_participant IS NOT OLD.b_participant)
 AND EXISTS (SELECT 1 FROM qualifier_bo3_submissions s WHERE s.pairing_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'a pairing with captured Bo3s keeps its sides');
END;

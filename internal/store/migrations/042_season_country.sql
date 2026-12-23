-- The country a team plays a season for (§2) belongs to that season's entry,
-- so a later change leaves finished seasons alone. teams.country is what the
-- next entry starts with.
ALTER TABLE season_teams ADD COLUMN country TEXT CHECK (country IS NULL OR country IN ('DE', 'AT', 'CH'));
UPDATE season_teams SET country = (SELECT country FROM teams WHERE id = team_id);

CREATE TRIGGER season_teams_country AFTER INSERT ON season_teams WHEN NEW.country IS NULL
BEGIN
    UPDATE season_teams SET country = (SELECT country FROM teams WHERE id = NEW.team_id)
    WHERE season_id = NEW.season_id AND team_id = NEW.team_id;
END;

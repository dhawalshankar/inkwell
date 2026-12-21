-- A player's own consent to their photo being public (Sebastian, 2026-12-19).
-- The account recording it states that the player is 16 or older and agreed;
-- no birth date is kept. Without a row the photo is stored but not shown, so
-- photos of players under 16 never are. Withdrawing deletes the row. The
-- team's consent (migration 023) no longer covers photos, only the team's
-- own links and Discord.
CREATE TABLE player_photo_consents (
    player_id    INTEGER PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    consented_at TEXT NOT NULL,
    recorded_by  INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);

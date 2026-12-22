-- A dach2027 duel whose games are all played, waiting for both teams to
-- confirm the result. Such a match keeps is_live, which also locks its decks
-- and date; only what is shown as live leaves it out.
ALTER TABLE matches ADD COLUMN in_review INTEGER NOT NULL DEFAULT 0;

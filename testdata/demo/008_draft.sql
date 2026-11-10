-- Phase 4: a draft room to try. Tintenfische Köln v Nachtfalter (match 126,
-- Saison 2, Spieltag 6, 16.11.2026, 19:30) has its judge and all six decks,
-- handed in the evening before, each team its decks from its last match.
-- The judge and Nachtfalter's manager can log in:
--
--   judge@example.org     inkwell-demo-judge
--   manager2@example.org  inkwell-demo-manager2
--
-- Public like the other demo passwords (003_admin.sql). The judge may open
-- the room early (/match/126), which makes every time gate count as passed.
INSERT INTO accounts (email, name, password_hash, created_at, password_at)
VALUES ('judge@example.org', 'Demo-Judge',
        '$argon2id$v=19$m=19456,t=2,p=1$zShsvgXisICiFHgzEqpijQ$d6FzB5Gt34uFQTkTLDILKkuL1wA5DeYSt672xfIq03Y',
        '2026-11-08T14:00:00Z', '2026-11-08T14:00:00Z'),
       ('manager2@example.org', 'Demo-Manager 2',
        '$argon2id$v=19$m=19456,t=2,p=1$HL9gs6ZXav0oY9gp8YxwSw$lPISWyhWSQdHn+0fyHuO1PMJPGtDd9X+apE1+xptioA',
        '2026-11-08T14:00:00Z', '2026-11-08T14:00:00Z')
ON CONFLICT (email) DO NOTHING;

INSERT OR IGNORE INTO account_roles (account_id, role)
SELECT id, 'judge' FROM accounts WHERE email = 'judge@example.org';
INSERT OR IGNORE INTO account_roles (account_id, role)
SELECT id, 'manager' FROM accounts WHERE email = 'manager2@example.org';

INSERT OR IGNORE INTO team_managers (team_id, account_id, added_at, added_by)
SELECT 7, id, '2026-11-08T14:00:00Z', (SELECT id FROM accounts WHERE email = 'admin@example.org')
FROM accounts WHERE email = 'manager2@example.org';

UPDATE matches SET judge_id = (SELECT id FROM accounts WHERE email = 'judge@example.org') WHERE id = 126;

INSERT INTO deck_submissions (match_id, team_id, slot, player_id, name, inks, list, submitted_at)
SELECT 126, team_id, slot, player_id, name, inks, list, '2026-11-15T19:00:00Z'
FROM deck_submissions
WHERE (match_id = 122 AND team_id = 1) OR (match_id = 121 AND team_id = 7)
ORDER BY team_id, slot;

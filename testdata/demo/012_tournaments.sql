-- Phase 6 steps 1-2: the qualifier for Saison 2's relegation spot. Registration
-- is open; two teams are in and checked in, each with a manager who can log in:
--
--   quali@example.org   inkwell-demo-quali   Wolkenschmiede Würzburg
--   quali2@example.org  inkwell-demo-quali2  Federkiel Freiburg
--
-- Public like the other demo passwords (003_admin.sql). One more registration
-- waits for an admin in /admin/qualifikation. Nothing has been paired yet.
INSERT INTO tournaments (season_id, slug, name, starts_at, registration_until, registration_open, public,
                         rounds_total, round_minutes, info, created_at)
VALUES (2, 'qualifikation-saison-3', 'Qualifikation Saison 3', '2026-12-12T09:00:00Z', '2026-12-05T19:00:00Z', 1, 1,
        3, 60, 'Gespielt wird online im Discord der Liga. Bringt pro Begegnung drei Spielerinnen oder Spieler an die Tische.',
        '2026-11-08T15:00:00Z');

INSERT INTO accounts (email, name, password_hash, created_at, password_at)
VALUES ('quali@example.org', 'Demo-Quali-Manager',
        '$argon2id$v=19$m=19456,t=2,p=1$FyHGRFQengO/vNjWNMf9Sw$9ImR490cWzFoUKPRj0DjshwiUrtVClQZFQR3om5Gpeo',
        '2026-11-08T15:00:00Z', '2026-11-08T15:00:00Z'),
       ('quali2@example.org', 'Demo-Quali-Manager 2',
        '$argon2id$v=19$m=19456,t=2,p=1$9fTS9pz0jPYiK6dGJJZ6mA$hijfL2YDWfncrOQv+/+5k/qGnwGKT+rUwz6K+6rAzYc',
        '2026-11-08T15:00:00Z', '2026-11-08T15:00:00Z')
ON CONFLICT (email) DO NOTHING;

INSERT OR IGNORE INTO account_roles (account_id, role)
SELECT id, 'manager' FROM accounts WHERE email IN ('quali@example.org', 'quali2@example.org');

INSERT INTO teams (slug, name, short, active, founded) VALUES
    ('wolkenschmiede-wuerzburg', 'Wolkenschmiede Würzburg', 'WSW', 0, '2026'),
    ('federkiel-freiburg', 'Federkiel Freiburg', 'FKF', 0, '2026');

INSERT OR IGNORE INTO team_managers (team_id, account_id, added_at, added_by)
SELECT t.id, a.id, '2026-11-08T15:00:00Z', (SELECT id FROM accounts WHERE email = 'admin@example.org')
FROM teams t, accounts a
WHERE (t.slug = 'wolkenschmiede-wuerzburg' AND a.email = 'quali@example.org')
   OR (t.slug = 'federkiel-freiburg' AND a.email = 'quali2@example.org');

INSERT INTO participants (tournament_id, team_id, seed, checked_in_at, created_at)
SELECT (SELECT id FROM tournaments WHERE slug = 'qualifikation-saison-3'), t.id, s.seed, '2026-11-08T16:00:00Z',
       '2026-11-08T15:30:00Z'
FROM teams t JOIN (SELECT 'wolkenschmiede-wuerzburg' AS slug, 1 AS seed UNION ALL SELECT 'federkiel-freiburg', 2) s
     ON s.slug = t.slug;

INSERT INTO players (slug, name, nickname) VALUES
    ('wanda-riedel', 'Wanda Riedel', NULL),
    ('oskar-lindner', 'Oskar Lindner', 'Wolke'),
    ('mira-sommer', 'Mira Sommer', NULL),
    ('tilo-brandt', 'Tilo Brandt', NULL),
    ('ines-vogt', 'Ines Vogt', NULL),
    ('fenja-holz', 'Fenja Holz', 'Feder'),
    ('ruben-kessler', 'Ruben Kessler', NULL),
    ('alma-graf', 'Alma Graf', NULL),
    ('levin-ostertag', 'Levin Ostertag', NULL),
    ('nele-sturm', 'Nele Sturm', NULL);

INSERT INTO t_roster (participant_id, player_id, added_at)
SELECT pa.id, p.id, '2026-11-08T15:30:00Z'
FROM participants pa JOIN teams t ON t.id = pa.team_id, players p
WHERE (t.slug = 'wolkenschmiede-wuerzburg'
       AND p.slug IN ('wanda-riedel', 'oskar-lindner', 'mira-sommer', 'tilo-brandt', 'ines-vogt'))
   OR (t.slug = 'federkiel-freiburg'
       AND p.slug IN ('fenja-holz', 'ruben-kessler', 'alma-graf', 'levin-ostertag', 'nele-sturm'));

-- Three decks each, the lists borrowed from Saison 2's match 122.
INSERT INTO t_decks (participant_id, slot, player_id, name, inks, list, submitted_at)
SELECT pa.id, d.slot, p.id, NULL, d.inks, d.list, '2026-11-08T17:00:00Z'
FROM deck_submissions d,
     participants pa JOIN teams t ON t.id = pa.team_id,
     players p
WHERE d.match_id = 122 AND d.team_id = 1 AND t.slug = 'wolkenschmiede-wuerzburg'
  AND p.slug = CASE d.slot WHEN 1 THEN 'wanda-riedel' WHEN 2 THEN 'oskar-lindner' ELSE 'mira-sommer' END;

INSERT INTO t_decks (participant_id, slot, player_id, name, inks, list, submitted_at)
SELECT pa.id, d.slot, p.id, NULL, d.inks, d.list, '2026-11-08T17:00:00Z'
FROM deck_submissions d,
     participants pa JOIN teams t ON t.id = pa.team_id,
     players p
WHERE d.match_id = 122 AND d.team_id = 2 AND t.slug = 'federkiel-freiburg'
  AND p.slug = CASE d.slot WHEN 1 THEN 'fenja-holz' WHEN 2 THEN 'ruben-kessler' ELSE 'alma-graf' END;

INSERT INTO quali_registrations (tournament_id, team_name, email, manager_name, discord, players, created_at)
SELECT id, 'Funkelfeder Fulda', 'funkelfeder@example.org', 'Demo-Kontakt', 'funkelfeder.demo',
       '[{"name":"Paula Funk","nickname":null},{"name":"Jakob Feder","nickname":"Jojo"},{"name":"Lina Brück","nickname":null},{"name":"Emil Sandt","nickname":null},{"name":"Rosa Kling","nickname":null}]',
       '2026-11-08T18:00:00Z'
FROM tournaments WHERE slug = 'qualifikation-saison-3';

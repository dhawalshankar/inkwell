-- Warnings in the running Saison 2 for /admin/verwarnungen: Deniz Krüger
-- (Tintenfische Köln) twice, a revoked one for Glimmer Gang, and a point
-- deduction for Glimmer Gang that the table shows.
INSERT INTO warnings (id, season_id, team_id, player_id, match_id, category_id, note, issued_by, issued_at, revoked_at)
SELECT 1, 2, 1, 3, 105, (SELECT id FROM warning_categories WHERE name = 'Verspätung'),
       'Zehn Minuten nach Beginn noch nicht im Voice.', (SELECT id FROM accounts WHERE email = 'admin@example.org'),
       '2026-09-11T18:45:00Z', NULL
UNION ALL
SELECT 2, 2, 1, 3, NULL, (SELECT id FROM warning_categories WHERE name = 'Spielfehler'),
       'Eine Karte zu viel gezogen, vom Judge korrigiert.', (SELECT id FROM accounts WHERE email = 'admin@example.org'),
       '2026-10-01T19:10:00Z', NULL
UNION ALL
SELECT 3, 2, 2, NULL, 104, (SELECT id FROM warning_categories WHERE name = 'Unsportliches Verhalten'),
       'Nach Rücksprache mit beiden Teams zurückgezogen.', (SELECT id FROM accounts WHERE email = 'admin@example.org'),
       '2026-09-10T20:30:00Z', '2026-09-12T10:00:00Z'
UNION ALL
SELECT 4, 2, 2, NULL, NULL, (SELECT id FROM warning_categories WHERE name = 'Punktabzug'),
       'Kader zum zweiten Mal zu spät gemeldet.', (SELECT id FROM accounts WHERE email = 'admin@example.org'),
       '2026-10-05T12:00:00Z', NULL;

INSERT INTO point_deductions (season_id, team_id, points, reason, warning_id, created_by, created_at)
VALUES (2, 2, 1, 'Kader zum zweiten Mal zu spät gemeldet.', 4,
        (SELECT id FROM accounts WHERE email = 'admin@example.org'), '2026-10-05T12:00:00Z');

-- Phase 6 step 4: the community area. Four fictional stores (with map
-- positions), six past events with results and four upcoming ones, eight
-- community players, of whom "Anton W." is linked to the league player Anton
-- Wolf, and three calendar entries beside the matchdays. Event 6 doesn't count.
INSERT INTO stores (id, name, address, city, state, lat, lng, website, created_at) VALUES
    (1, 'Spielwiese am Dom', 'Tintengasse 1', 'Köln', 'NRW', 50.9413, 6.9583, 'https://spielwiese.example', '2026-09-01T10:00:00Z'),
    (2, 'Würfelturm', 'Hafenkai 12', 'Hamburg', 'HH', 53.5450, 9.9670, NULL, '2026-09-01T10:00:00Z'),
    (3, 'Kartenhaus Isartor', NULL, 'München', 'BY', 48.1351, 11.5820, 'https://kartenhaus.example', '2026-09-01T10:00:00Z'),
    (4, 'Drachenhort', 'Am Markt 3', 'Leipzig', 'SN', NULL, NULL, NULL, '2026-09-01T10:00:00Z');

INSERT INTO community_players (id, name, name_key, player_id, created_at) VALUES
    (1, 'Mira K.', 'mira k.', NULL, '2026-10-01T20:00:00Z'),
    (2, 'Lumen', 'lumen', NULL, '2026-10-01T20:00:00Z'),
    (3, 'Pixelfuchs', 'pixelfuchs', NULL, '2026-10-01T20:00:00Z'),
    (4, 'Anton W.', 'anton w.', 1, '2026-10-01T20:00:00Z'),
    (5, 'Sternenstaub', 'sternenstaub', NULL, '2026-10-01T20:00:00Z'),
    (6, 'Ole B.', 'ole b.', NULL, '2026-10-01T20:00:00Z'),
    (7, 'Nachteule', 'nachteule', NULL, '2026-10-18T20:00:00Z'),
    (8, 'Federkiel', 'federkiel', NULL, '2026-10-18T20:00:00Z');

INSERT INTO community_events (id, store_id, name, starts_at, category, format, capacity, signup_url, counted, excluded_reason, created_at) VALUES
    (1, 1, 'Donnerstagsrunde', '2026-10-01T17:00:00Z', 'locals', 'Core Constructed', 16, NULL, 1, NULL, '2026-09-20T10:00:00Z'),
    (2, 1, 'Donnerstagsrunde', '2026-10-15T17:00:00Z', 'locals', 'Core Constructed', 16, NULL, 1, NULL, '2026-09-20T10:00:00Z'),
    (3, 2, 'Set-Meisterschaft Herbst', '2026-10-18T09:00:00Z', 'setchamps', 'Core Constructed', 32, NULL, 1, NULL, '2026-09-20T10:00:00Z'),
    (4, 3, 'Freitagsturnier', '2026-10-23T17:00:00Z', 'locals', 'Infinity', 24, NULL, 1, NULL, '2026-09-20T10:00:00Z'),
    (5, 4, 'Großes Herbstturnier', '2026-11-01T09:00:00Z', 'major', 'Core Constructed', 128, NULL, 1, NULL, '2026-09-20T10:00:00Z'),
    (6, 1, 'Probelauf', '2026-11-05T17:00:00Z', 'locals', NULL, NULL, NULL, 0, 'Testturnier ohne Wertung', '2026-11-01T10:00:00Z'),
    (7, 1, 'Donnerstagsrunde', '2027-01-14T17:00:00Z', 'locals', 'Core Constructed', 16, 'https://anmeldung.example/spielwiese', 1, NULL, '2026-11-01T10:00:00Z'),
    (8, 3, 'Freitagsturnier', '2027-01-22T17:00:00Z', 'locals', 'Infinity', 24, NULL, 1, NULL, '2026-11-01T10:00:00Z'),
    (9, 2, 'Set-Meisterschaft Winter', '2027-02-20T09:00:00Z', 'setchamps', 'Core Constructed', 32, NULL, 1, NULL, '2026-11-01T10:00:00Z'),
    (10, 4, 'Frühjahrs-Challenge', '2027-03-06T09:00:00Z', 'dlc', 'Core Constructed', 256, NULL, 1, NULL, '2026-11-01T10:00:00Z');

INSERT INTO community_results (event_id, player_id, place, wins, losses, draws, points) VALUES
    (1, 1, 1, 3, 0, 0, NULL), (1, 2, 2, 2, 1, 0, NULL), (1, 3, 3, 1, 1, 1, NULL), (1, 4, 4, 1, 2, 0, NULL), (1, 5, 5, 0, 2, 1, NULL),
    (2, 2, 1, 3, 0, 0, NULL), (2, 1, 2, 2, 1, 0, NULL), (2, 4, 3, 2, 1, 0, NULL), (2, 6, 4, 0, 3, 0, NULL),
    (3, 1, 1, 4, 0, 1, NULL), (3, 7, 2, 4, 1, 0, NULL), (3, 3, 3, 3, 1, 1, NULL), (3, 8, 4, 3, 2, 0, NULL),
    (3, 5, 5, 2, 2, 1, NULL), (3, 2, 6, 2, 3, 0, NULL), (3, 6, 7, 1, 4, 0, NULL),
    (4, 3, 1, 3, 0, 0, NULL), (4, 5, 2, 2, 1, 0, NULL), (4, 8, 3, 1, 2, 0, NULL),
    (5, 7, 1, 6, 0, 1, NULL), (5, 1, 2, 5, 2, 0, NULL), (5, 4, 3, 5, 2, 0, NULL), (5, 2, 4, 4, 2, 1, NULL),
    (5, 3, 5, 4, 3, 0, NULL), (5, 6, 6, 3, 4, 0, NULL),
    (6, 6, 1, 2, 0, 0, 6), (6, 4, 2, 0, 2, 0, 0);

INSERT INTO calendar_events (id, title, starts_on, ends_on, kind, location, url, created_at) VALUES
    (1, 'Winterpause', '2026-12-21', '2027-01-04', 'league', NULL, NULL, '2026-11-01T10:00:00Z'),
    (2, 'Neues Set erscheint', '2027-02-20', NULL, 'external', NULL, NULL, '2026-11-01T10:00:00Z'),
    (3, 'Frühjahrs-Challenge', '2027-03-06', '2027-03-07', 'community', 'Drachenhort, Leipzig', '/community/events/10', '2026-11-01T10:00:00Z');

-- Warnings and point deductions (/admin/verwarnungen). A category says what a
-- warning is for and what usually follows; admins edit the list. Only a
-- point deduction changes the table: its points come off the team's match
-- points for the season.
CREATE TABLE warning_categories (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE CHECK (name <> ''),
    description TEXT NOT NULL DEFAULT '',
    penalty     TEXT NOT NULL DEFAULT 'warning' CHECK (penalty IN (
        'warning', 'game_loss', 'match_loss', 'point_deduction', 'disqualification', 'team_ban')),
    -- What a deduction in this category suggests; only point_deduction has one.
    points      INTEGER CHECK (points > 0),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    -- An inactive category keeps its warnings but can't be picked for new ones.
    active      INTEGER NOT NULL DEFAULT 1,
    CHECK ((penalty = 'point_deduction') = (points IS NOT NULL))
);

-- player_id is NULL for a warning to the whole team. A revoked warning stays
-- for the record but no longer counts.
CREATE TABLE warnings (
    id          INTEGER PRIMARY KEY,
    season_id   INTEGER NOT NULL,
    team_id     INTEGER NOT NULL,
    player_id   INTEGER REFERENCES players(id),
    match_id    INTEGER REFERENCES matches(id) ON DELETE SET NULL,
    category_id INTEGER NOT NULL REFERENCES warning_categories(id),
    note        TEXT NOT NULL DEFAULT '',
    issued_by   INTEGER REFERENCES accounts(id),
    issued_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    revoked_at  TEXT,
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);

CREATE INDEX warnings_by_season ON warnings (season_id, team_id);
CREATE INDEX warnings_by_player ON warnings (player_id) WHERE player_id IS NOT NULL;
CREATE INDEX warnings_by_match ON warnings (match_id) WHERE match_id IS NOT NULL;

-- warning_id is the warning a deduction was issued with, if any; deleting
-- the warning can leave the deduction standing.
CREATE TABLE point_deductions (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL,
    team_id    INTEGER NOT NULL,
    points     INTEGER NOT NULL CHECK (points > 0),
    reason     TEXT NOT NULL DEFAULT '',
    warning_id INTEGER UNIQUE REFERENCES warnings(id) ON DELETE SET NULL,
    created_by INTEGER REFERENCES accounts(id),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);

CREATE INDEX point_deductions_by_season ON point_deductions (season_id, team_id);

-- A starting list in our own words; the league's rulebook decides the details.
INSERT INTO warning_categories (name, description, penalty, points, sort_order) VALUES
    ('Kamera und Technik', 'Kamera, Mikrofon, Sleeves oder Aufbau nicht wie vorgeschrieben; schwerer bei Ausfällen ohne Aufzeichnung.', 'warning', NULL, 10),
    ('Deckliste', 'Liste zu spät abgegeben oder vom Deck abweichend, ohne Einfluss aufs Spiel.', 'warning', NULL, 20),
    ('Illegales Deck', 'Falsch gelistete Karten mit Einfluss aufs Spiel, unzulässige Karten oder Kartenzahl.', 'game_loss', NULL, 30),
    ('Verspätung', 'Wenige Minuten nach Rundenbeginn noch nicht spielbereit im Kanal.', 'warning', NULL, 40),
    ('Nicht angetreten', 'Eine Person erscheint nicht zu ihrem Einzelspiel.', 'match_loss', NULL, 50),
    ('Hilfe von außen', 'Absprachen im Team nach Matchbeginn oder Coaching während des Spiels.', 'game_loss', NULL, 60),
    ('Slow Play', 'Verzögertes Spiel; absichtliches Zeitschinden wiegt schwerer.', 'warning', NULL, 70),
    ('Spielfehler', 'Unbeabsichtigter Regelverstoß im Spiel, etwa zu viele Karten gezogen.', 'warning', NULL, 80),
    ('Unsportliches Verhalten', 'Beleidigungen, aggressives Auftreten oder Ablenken des Gegners.', 'warning', NULL, 90),
    ('Betrug', 'Absichtliches Täuschen oder Manipulieren von Deck, Hand oder Würfen.', 'match_loss', NULL, 100),
    ('Punktabzug', 'Wiederholte oder gehäufte Verstöße; mit den Headjudges bzw. dem Ligarat entschieden.', 'point_deduction', 1, 110),
    ('Ausschluss', 'Ausschluss einer Person vom laufenden Spieltag, etwa nach diskriminierendem Verhalten.', 'disqualification', NULL, 120),
    ('Team-Ausschluss', 'Ein Team steigt vorzeitig aus oder wird für die Saison gesperrt.', 'team_ban', NULL, 130);

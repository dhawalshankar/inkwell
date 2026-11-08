-- Warnings and point deductions (/admin/verwarnungen). A category says what a
-- warning is for and what usually follows; admins edit the list. Only a
-- point deduction changes the table: its points come off the team's match
-- points for the season.
CREATE TABLE warning_categories (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE CHECK (name <> ''),
    description TEXT NOT NULL DEFAULT '',
    penalty     TEXT NOT NULL DEFAULT 'warning' CHECK (penalty IN (
        'warning', 'game_loss', 'match_loss', 'point_deduction', 'disqualification')),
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
    ('Verspätung', 'Ein Team oder eine Person ist zum angesetzten Termin nicht spielbereit.', 'warning', NULL, 10),
    ('Spielfehler', 'Ein Fehler im Spielablauf, etwa eine falsch gezogene oder vergessene Karte.', 'warning', NULL, 20),
    ('Deckliste', 'Das gespielte Deck passt nicht zur abgegebenen Deckliste.', 'game_loss', NULL, 30),
    ('Unsportliches Verhalten', 'Respektloser Umgang mit Gegnern, Judges oder Zuschauern.', 'warning', NULL, 40),
    ('Nicht angetreten', 'Das Team ist zu einem Spiel nicht angetreten.', 'match_loss', NULL, 50),
    ('Punktabzug', 'Schwerer oder wiederholter Verstoß: die Judges ziehen Tabellenpunkte ab.', 'point_deduction', 1, 60),
    ('Betrug', 'Absichtliches Täuschen oder Manipulieren.', 'disqualification', NULL, 70);

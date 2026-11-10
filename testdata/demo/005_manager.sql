-- A demo team manager for /manager, looking after Tintenfische Köln (Saison 2):
--
--   email    manager@example.org
--   password inkwell-demo-manager
--
-- Public like the demo admin's password (003_admin.sql), and fine for the same
-- reasons. An account that already has this email keeps its state but gets
-- the manager role and the team.
INSERT INTO accounts (email, name, password_hash, created_at, password_at)
VALUES ('manager@example.org', 'Demo-Manager',
        '$argon2id$v=19$m=19456,t=2,p=1$RkGPe2dhXngZFJWHsK3N6Q$yT5yu8s5hjHj1jIbz1pWw/aF4Ma88he2kTQaN7s1sIw',
        '2026-11-08T12:00:00Z', '2026-11-08T12:00:00Z')
ON CONFLICT (email) DO NOTHING;

INSERT OR IGNORE INTO account_roles (account_id, role)
SELECT id, 'manager' FROM accounts WHERE email = 'manager@example.org';

INSERT OR IGNORE INTO team_managers (team_id, account_id, added_at, added_by)
SELECT 1, id, '2026-11-08T12:00:00Z', (SELECT id FROM accounts WHERE email = 'admin@example.org')
FROM accounts WHERE email = 'manager@example.org';

INSERT OR IGNORE INTO onboarding_steps (team_id, step, done_at, done_by)
SELECT 1, 'rules', '2026-11-08T12:30:00Z', id FROM accounts WHERE email = 'manager@example.org';

INSERT INTO audit_log (account_id, action, target, detail)
SELECT NULL, 'manager.add', 'Tintenfische Köln', json_object('account', id, 'demo', json('true'))
FROM accounts WHERE email = 'manager@example.org';

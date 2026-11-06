-- A starting admin for demo databases (staging, local `go run . seed`), so the
-- admin area can be used right after a deploy without the bootstrap invite:
--
--   email    admin@example.org
--   password inkwell-demo-admin
--
-- This password is public to everyone who can read this repository. That is
-- fine only because the demo seed never reaches real data (store.SeedDemo
-- refuses a database without its marker) and staging sits behind SSO. Change
-- it at /konto on staging if you like; the seed never touches it again.
--
-- An account that already has this email (invited by hand on staging) is left
-- as it is, but it gets the admin role. The seed must not fail on it: a failing
-- seed stops the server from starting.
INSERT INTO accounts (email, name, password_hash, created_at, password_at)
VALUES ('admin@example.org', 'Demo-Admin',
        '$argon2id$v=19$m=19456,t=2,p=1$mcqVx3CHiVzf2ri3MSbe1w$wATvDlRk0jTyg7X/YC4htcgd2La7VlU7mvByvIEqIE4',
        '2026-11-06T12:00:00Z', '2026-11-06T12:00:00Z')
ON CONFLICT (email) DO NOTHING;

INSERT OR IGNORE INTO account_roles (account_id, role)
SELECT id, 'admin' FROM accounts WHERE email = 'admin@example.org';

-- Shows up in /admin/aktivitaet like an account made on the command line.
INSERT INTO audit_log (account_id, action, target, detail)
VALUES (NULL, 'account.invite', 'admin@example.org', '{"roles":["admin"],"demo":true}');

-- The logins /api/public/site offers as one-click buttons (Store.DemoLogins).
-- They live only here and in databases filled from here, so a site with real
-- data has nothing to offer. The passwords are those of the accounts' own files.
INSERT INTO meta (key, value) VALUES ('demo_logins', json_array(
    json_object('email', 'admin@example.org', 'password', 'inkwell-demo-admin'),
    json_object('email', 'manager@example.org', 'password', 'inkwell-demo-manager'),
    json_object('email', 'manager2@example.org', 'password', 'inkwell-demo-manager2'),
    json_object('email', 'judge@example.org', 'password', 'inkwell-demo-judge'),
    json_object('email', 'streamer@example.org', 'password', 'inkwell-demo-streamer'),
    json_object('email', 'quali@example.org', 'password', 'inkwell-demo-quali'),
    json_object('email', 'quali2@example.org', 'password', 'inkwell-demo-quali2')
));

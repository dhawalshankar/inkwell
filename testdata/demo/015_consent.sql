-- Migration 023: consent to publish. Every demo team has agreed (Tintenfische
-- Köln through the demo manager, the others through the admin), so staging
-- still shows the players' photos; two teams have links of their own. The
-- demo streamer has agreed too, Funkenfee hasn't, so her profile shows the
-- hidden state.
UPDATE teams SET publish_consent_at = '2026-11-08T16:00:00Z',
    publish_consent_by = (SELECT id FROM accounts WHERE email = 'admin@example.org')
WHERE publish_consent_at IS NULL;

UPDATE teams SET publish_consent_by = (SELECT id FROM accounts WHERE email = 'manager@example.org'),
    homepage = 'https://tintenfische.example', instagram = 'https://instagram.example/tintenfische',
    twitch = 'https://www.twitch.tv/tintenfische'
WHERE slug = 'tintenfische-koeln';

UPDATE teams SET youtube = 'https://www.youtube.com/@funkenflug', twitter_x = 'https://x.example/funkenflug'
WHERE slug = 'funkenflug-hamburg';

UPDATE streamers SET publish_consent_at = '2026-11-08T16:00:00Z',
    publish_consent_by = (SELECT id FROM accounts WHERE email = 'streamer@example.org')
WHERE slug = 'demo-streamer';

-- Phase 5 step 2: a caster briefing for Kartenkobolde v Die Wandelnden
-- Laternen (match 127), which the demo streamer (010_streamers.sql) streams:
-- /caster#inkwell-demo-caster (token_hash is its SHA-256). The link needs only
-- the match, so it stays valid without 010.
INSERT INTO caster_links (match_id, token_hash, label, created_at, created_by, expires_at)
VALUES (127, X'ec2fd7720ab2b71e35f15eb544ebe473bbb6bda0498b067a128c2b34856671dd', 'Demo-Caster', '2026-11-08T14:00:00Z',
        (SELECT id FROM accounts WHERE email = 'streamer@example.org'), '2027-12-31T23:00:00Z');

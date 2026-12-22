-- An addition or transfer entered by mistake is voided, not deleted: it ends,
-- no longer counts against the team's two additions, and stays on record with
-- the admin's reason.
ALTER TABLE roster_memberships ADD COLUMN voided_at TEXT CHECK (voided_at IS NULL OR left_at IS NOT NULL);
ALTER TABLE roster_memberships ADD COLUMN voided_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;
ALTER TABLE roster_memberships ADD COLUMN void_reason TEXT CHECK ((void_reason IS NULL) = (voided_at IS NULL));

-- The stint that ended in the same step to make room for this one.
ALTER TABLE roster_memberships ADD COLUMN replaced_id INTEGER REFERENCES roster_memberships(id);

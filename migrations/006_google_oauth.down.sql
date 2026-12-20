DROP INDEX IF EXISTS idx_organizations_google_id;

ALTER TABLE organizations
DROP COLUMN IF EXISTS google_id;

-- Add nullable unique google_id column for Google OAuth login
ALTER TABLE organizations
ADD COLUMN IF NOT EXISTS google_id TEXT UNIQUE;

CREATE INDEX IF NOT EXISTS idx_organizations_google_id ON organizations(google_id);

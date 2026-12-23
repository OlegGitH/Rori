-- +goose Up
ALTER TABLE organizations ADD COLUMN identity_updated_at timestamptz;
ALTER TABLE users ADD COLUMN identity_updated_at timestamptz;
ALTER TABLE organization_memberships ADD COLUMN identity_updated_at timestamptz;

-- +goose Down
ALTER TABLE organization_memberships DROP COLUMN identity_updated_at;
ALTER TABLE users DROP COLUMN identity_updated_at;
ALTER TABLE organizations DROP COLUMN identity_updated_at;

-- +goose Up
ALTER TABLE projects
ADD COLUMN project_type text NOT NULL DEFAULT 'general'
CHECK (project_type IN ('general','software_delivery','research','security_operations','operations'));

-- +goose Down
ALTER TABLE projects DROP COLUMN project_type;

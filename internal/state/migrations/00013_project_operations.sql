-- +goose Up
ALTER TABLE projects
ADD COLUMN development_status text NOT NULL DEFAULT 'planning'
  CHECK (development_status IN ('planning','development','testing','review','ready','maintenance','paused')),
ADD COLUMN deployment_status text NOT NULL DEFAULT 'not_deployed'
  CHECK (deployment_status IN ('not_deployed','deploying','online','degraded','failed','offline')),
ADD COLUMN version text NOT NULL DEFAULT '',
ADD COLUMN repository_url text NOT NULL DEFAULT '',
ADD COLUMN application_url text NOT NULL DEFAULT '',
ADD COLUMN logs_url text NOT NULL DEFAULT '';

UPDATE projects SET
  development_status='development', deployment_status='online', version='0.2.0',
  application_url='http://127.0.0.1:3000/dashboard', logs_url='http://127.0.0.1:3000/activity'
WHERE title='JARVIS v1.0';

UPDATE projects SET
  development_status='development', deployment_status='online', version='0.1.0',
  application_url='http://127.0.0.1:3100/radar', logs_url='http://127.0.0.1:3000/activity'
WHERE title='World Future Radar';

-- +goose Down
ALTER TABLE projects
DROP COLUMN logs_url,
DROP COLUMN application_url,
DROP COLUMN repository_url,
DROP COLUMN version,
DROP COLUMN deployment_status,
DROP COLUMN development_status;

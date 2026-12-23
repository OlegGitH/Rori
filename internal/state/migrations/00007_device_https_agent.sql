-- +goose Up
ALTER TABLE devices
 ADD COLUMN connection_mode text NOT NULL DEFAULT 'temporal_activity'
  CHECK (connection_mode IN ('temporal_activity','https_pull')),
 ADD COLUMN last_transfer_at timestamptz,
 ADD COLUMN bytes_to_device bigint NOT NULL DEFAULT 0 CHECK (bytes_to_device >= 0),
 ADD COLUMN bytes_from_device bigint NOT NULL DEFAULT 0 CHECK (bytes_from_device >= 0);

ALTER TABLE device_jobs
 ADD COLUMN lease_until timestamptz,
 ADD COLUMN delivery_attempts integer NOT NULL DEFAULT 0 CHECK (delivery_attempts >= 0);

CREATE INDEX device_jobs_http_delivery
 ON device_jobs(device_id, created_at)
 WHERE status IN ('dispatched','running');

-- +goose Down
DROP INDEX device_jobs_http_delivery;
ALTER TABLE device_jobs DROP COLUMN delivery_attempts, DROP COLUMN lease_until;
ALTER TABLE devices DROP COLUMN bytes_from_device, DROP COLUMN bytes_to_device,
 DROP COLUMN last_transfer_at, DROP COLUMN connection_mode;

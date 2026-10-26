-- +goose Up
ALTER TABLE radar_events
 ADD COLUMN image_url text NOT NULL DEFAULT '',
 ADD COLUMN image_alt text NOT NULL DEFAULT '',
 ADD COLUMN image_attribution text NOT NULL DEFAULT '',
 ADD COLUMN image_source_url text NOT NULL DEFAULT '',
 ADD COLUMN image_license text NOT NULL DEFAULT '',
 ADD COLUMN image_kind text NOT NULL DEFAULT 'illustration'
 CHECK (image_kind IN ('editorial','illustration','none'));

CREATE TABLE radar_refresh_runs (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('RFR', number)) STORED UNIQUE,
 project_id text REFERENCES projects,
 jarvis_run_id text REFERENCES runs,
 requested_by text NOT NULL,
 provider text NOT NULL,
 status text NOT NULL CHECK (status IN ('running','completed','failed')),
 item_count integer NOT NULL DEFAULT 0 CHECK (item_count >= 0),
 summary text NOT NULL DEFAULT '',
 error text NOT NULL DEFAULT '',
 started_at timestamptz NOT NULL DEFAULT now(),
 completed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX radar_one_active_refresh ON radar_refresh_runs ((status)) WHERE status='running';
CREATE INDEX radar_refresh_latest ON radar_refresh_runs (started_at DESC);

CREATE TABLE radar_live_news (
 id text PRIMARY KEY,
 refresh_id text NOT NULL REFERENCES radar_refresh_runs,
 url text NOT NULL UNIQUE,
 title text NOT NULL,
 summary text NOT NULL DEFAULT '',
 publisher text NOT NULL,
 domain text NOT NULL,
 language text NOT NULL DEFAULT 'en',
 published_at timestamptz NOT NULL,
 retrieved_at timestamptz NOT NULL DEFAULT now(),
 image_url text NOT NULL DEFAULT '',
 image_alt text NOT NULL DEFAULT '',
 image_attribution text NOT NULL DEFAULT '',
 image_source_url text NOT NULL DEFAULT '',
 image_license text NOT NULL DEFAULT '',
 image_validated boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX radar_live_news_published ON radar_live_news (published_at DESC);

UPDATE radar_events SET
 image_alt = title || ' — analytical illustration',
 image_attribution = 'World Future Radar',
 image_license = 'Original analytical illustration',
 image_kind = 'illustration';

-- +goose Down
DROP TABLE radar_live_news;
DROP TABLE radar_refresh_runs;
ALTER TABLE radar_events
 DROP COLUMN image_url,
 DROP COLUMN image_alt,
 DROP COLUMN image_attribution,
 DROP COLUMN image_source_url,
 DROP COLUMN image_license,
 DROP COLUMN image_kind;

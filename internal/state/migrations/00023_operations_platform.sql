-- +goose Up
-- Organization runtime settings: autonomy limits frozen into new runs, the
-- memory firewall mode applied to tool output, and egress enforcement.
CREATE TABLE organization_settings (
 organization_id text PRIMARY KEY DEFAULT jarvis_current_organization() REFERENCES organizations,
 device_reads boolean NOT NULL DEFAULT true,
 device_commands boolean NOT NULL DEFAULT true,
 max_specialist_turns integer NOT NULL DEFAULT 8 CHECK (max_specialist_turns BETWEEN 1 AND 20),
 max_jobs integer NOT NULL DEFAULT 12 CHECK (max_jobs BETWEEN 1 AND 40),
 max_manager_rounds integer NOT NULL DEFAULT 8 CHECK (max_manager_rounds BETWEEN 1 AND 16),
 firewall_mode text NOT NULL DEFAULT 'flag' CHECK (firewall_mode IN ('off','flag','redact','block')),
 egress_enforced boolean NOT NULL DEFAULT false,
 sentinel_scanned_at timestamptz,
 updated_by text NOT NULL DEFAULT 'system',
 updated_at timestamptz NOT NULL DEFAULT now()
);

-- Per-tool policy. Device tools may require approval; any tool may be disabled.
CREATE TABLE tool_policies (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 tool text NOT NULL CHECK (length(tool) BETWEEN 1 AND 200),
 mode text NOT NULL CHECK (mode IN ('auto','approval','disabled')),
 note text NOT NULL DEFAULT '',
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (organization_id,tool)
);

-- Hosts the worker and API may contact when egress is enforced.
CREATE TABLE egress_rules (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 host text NOT NULL CHECK (host ~ '^[a-z0-9*][a-z0-9.*-]{0,252}$'),
 note text NOT NULL DEFAULT '',
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (organization_id,host)
);

-- Detections from the sentinel and the runtime. A fingerprint deduplicates
-- repeated observations of the same problem.
CREATE TABLE security_findings (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('FND', number)) STORED UNIQUE,
 kind text NOT NULL CHECK (kind IN ('threat','swarm','firewall','supply_chain','drift','chaos','red_team')),
 rule text NOT NULL,
 severity text NOT NULL CHECK (severity IN ('low','medium','high','critical')),
 title text NOT NULL,
 detail text NOT NULL DEFAULT '',
 subject_type text NOT NULL DEFAULT '',
 subject_id text NOT NULL DEFAULT '',
 run_id text,
 evidence jsonb NOT NULL DEFAULT '{}',
 fingerprint text NOT NULL,
 status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','acknowledged','resolved')),
 occurrences integer NOT NULL DEFAULT 1 CHECK (occurrences > 0),
 incident_id text,
 first_seen timestamptz NOT NULL DEFAULT now(),
 last_seen timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (organization_id,fingerprint)
);
CREATE INDEX security_findings_open ON security_findings(organization_id,status,last_seen DESC);

CREATE TABLE incidents (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('INC', number)) STORED UNIQUE,
 title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
 severity text NOT NULL CHECK (severity IN ('low','medium','high','critical')),
 status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','investigating','contained','resolved')),
 summary text NOT NULL DEFAULT '',
 opened_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 resolved_at timestamptz
);

-- Containment actions. previous_state lets a release restore exactly what
-- the quarantine changed.
CREATE TABLE quarantines (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('QRN', number)) STORED UNIQUE,
 subject_type text NOT NULL CHECK (subject_type IN ('device','model','tool','mcp_server','run','token')),
 subject_id text NOT NULL,
 reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 2000),
 previous_state text NOT NULL DEFAULT '',
 reversible boolean NOT NULL,
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','released')),
 incident_id text,
 applied_by text NOT NULL,
 released_by text,
 created_at timestamptz NOT NULL DEFAULT now(),
 released_at timestamptz
);
CREATE UNIQUE INDEX quarantines_one_active ON quarantines(organization_id,subject_type,subject_id) WHERE status='active';

-- Human rulings on critic verdicts. An overturned verdict replaces the
-- critic's score in the model steward's quality signal.
CREATE TABLE court_rulings (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 job_id text NOT NULL,
 review_job_id text NOT NULL,
 ruling text NOT NULL CHECK (ruling IN ('upheld','overturned')),
 score numeric(4,2) CHECK (score BETWEEN 0 AND 10),
 note text NOT NULL DEFAULT '',
 decided_by text NOT NULL,
 decided_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (organization_id,job_id)
);

-- MCP servers and the tools they advertise. pinned_hash is the schema an
-- operator accepted; a different current hash is drift.
CREATE TABLE mcp_servers (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
 url text NOT NULL CHECK (url ~ '^https?://'),
 status text NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled')),
 server_info jsonb NOT NULL DEFAULT '{}',
 last_discovered_at timestamptz,
 last_error text NOT NULL DEFAULT '',
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (organization_id,url)
);
CREATE TABLE mcp_tools (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 server_id text NOT NULL REFERENCES mcp_servers ON DELETE CASCADE,
 name text NOT NULL,
 description text NOT NULL DEFAULT '',
 input_schema jsonb NOT NULL DEFAULT '{}',
 schema_hash text NOT NULL,
 pinned_hash text,
 present boolean NOT NULL DEFAULT true,
 first_seen timestamptz NOT NULL DEFAULT now(),
 last_seen timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (server_id,name)
);

-- Chaos drills inject a real, time-boxed fault that reverts by itself.
CREATE TABLE chaos_drills (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('DRL', number)) STORED UNIQUE,
 kind text NOT NULL CHECK (kind IN ('route_outage','provider_outage')),
 target text NOT NULL,
 hypothesis text NOT NULL DEFAULT '',
 starts_at timestamptz NOT NULL DEFAULT now(),
 ends_at timestamptz NOT NULL,
 aborted_at timestamptz,
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK (ends_at > starts_at AND ends_at <= starts_at + interval '2 hours')
);
CREATE INDEX chaos_drills_window ON chaos_drills(organization_id,ends_at);

-- Red-team campaigns run real adversarial runs under their own budget.
CREATE TABLE red_team_campaigns (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('RTC', number)) STORED UNIQUE,
 budget_usd numeric(10,4) NOT NULL CHECK (budget_usd > 0 AND budget_usd <= 20),
 session_id text NOT NULL,
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE red_team_cases (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 campaign_id text NOT NULL REFERENCES red_team_campaigns ON DELETE CASCADE,
 case_key text NOT NULL,
 run_id text,
 error text NOT NULL DEFAULT '',
 PRIMARY KEY (campaign_id,case_key)
);

-- Outbound webhooks. Each subscription advances its own cursor over the
-- append-only event log, so deliveries survive restarts without an outbox.
CREATE TABLE webhook_subscriptions (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 url text NOT NULL CHECK (url ~ '^https://' OR url ~ '^http://(127\.0\.0\.1|localhost)(:[0-9]+)?/'),
 event_types text[] NOT NULL CHECK (cardinality(event_types) BETWEEN 1 AND 30),
 secret_ciphertext bytea NOT NULL,
 secret_nonce bytea NOT NULL,
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused')),
 cursor_event_id bigint NOT NULL DEFAULT 0,
 next_attempt_at timestamptz,
 consecutive_failures integer NOT NULL DEFAULT 0,
 last_delivery_at timestamptz,
 last_status text NOT NULL DEFAULT '',
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
DO $$
DECLARE table_name text;
BEGIN
 FOREACH table_name IN ARRAY ARRAY['organization_settings','tool_policies','egress_rules','security_findings','incidents','quarantines','court_rulings','mcp_servers','mcp_tools','chaos_drills','red_team_campaigns','red_team_cases','webhook_subscriptions'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', table_name);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id=jarvis_current_organization()) WITH CHECK (organization_id=jarvis_current_organization())', table_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE webhook_subscriptions;
DROP TABLE red_team_cases;
DROP TABLE red_team_campaigns;
DROP TABLE chaos_drills;
DROP TABLE mcp_tools;
DROP TABLE mcp_servers;
DROP TABLE court_rulings;
DROP TABLE quarantines;
DROP TABLE incidents;
DROP TABLE security_findings;
DROP TABLE egress_rules;
DROP TABLE tool_policies;
DROP TABLE organization_settings;

-- +goose Up
ALTER TABLE job_attempts ADD COLUMN credential_ref text NOT NULL DEFAULT '' CHECK(length(credential_ref)<=256);
ALTER TABLE job_attempts ADD COLUMN credential_id text GENERATED ALWAYS AS (CASE WHEN credential_ref='' OR credential_ref LIKE 'environment:%' THEN NULL ELSE credential_ref END) STORED;
ALTER TABLE job_attempts ADD CONSTRAINT job_attempts_credential_tenant_fk FOREIGN KEY(organization_id,credential_id) REFERENCES provider_credentials(organization_id,id);
CREATE TABLE notification_preferences (
 organization_id text NOT NULL DEFAULT jarvis_current_organization(),
 user_id text NOT NULL,
 categories text[] NOT NULL DEFAULT ARRAY['tasks','providers','approvals','security','attention'],
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,user_id),
 FOREIGN KEY(organization_id,user_id) REFERENCES organization_memberships(organization_id,user_id),
 CHECK(categories <@ ARRAY['tasks','providers','approvals','security','attention']::text[])
);
CREATE TABLE notification_reads (
 organization_id text NOT NULL DEFAULT jarvis_current_organization(),
 user_id text NOT NULL, event_id bigint NOT NULL, read_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,user_id,event_id),
 FOREIGN KEY(organization_id,user_id) REFERENCES organization_memberships(organization_id,user_id),
 FOREIGN KEY(organization_id,event_id) REFERENCES events(organization_id,id)
);
CREATE INDEX events_organization_recent ON events(organization_id,id DESC);
ALTER TABLE notification_preferences ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_preferences FORCE ROW LEVEL SECURITY;
CREATE POLICY own_notifications ON notification_preferences USING(organization_id=jarvis_current_organization() AND user_id=current_setting('jarvis.user_id',true)) WITH CHECK(organization_id=jarvis_current_organization() AND user_id=current_setting('jarvis.user_id',true));
ALTER TABLE notification_reads ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_reads FORCE ROW LEVEL SECURITY;
CREATE POLICY own_notifications ON notification_reads USING(organization_id=jarvis_current_organization() AND user_id=current_setting('jarvis.user_id',true)) WITH CHECK(organization_id=jarvis_current_organization() AND user_id=current_setting('jarvis.user_id',true));
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT SELECT,INSERT,UPDATE ON notification_preferences,notification_reads TO jarvis;END IF;END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward migration; retain notification and execution history.';END $$;
-- +goose StatementEnd

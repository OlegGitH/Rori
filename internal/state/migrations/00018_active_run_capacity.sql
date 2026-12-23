-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION jarvis_has_run_capacity(p_organization text,p_user text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT p_organization=jarvis_current_organization()
  AND (SELECT count(*) FROM runs WHERE organization_id=p_organization AND status IN ('queued','running','waiting_provider','cancel_requested')) < 10
  AND (SELECT count(*) FROM runs r JOIN sessions s ON s.id=r.session_id AND s.organization_id=r.organization_id
       WHERE r.organization_id=p_organization AND s.owner_id=p_user AND r.status IN ('queued','running','waiting_provider','cancel_requested')) < 5
  AND (SELECT count(*) FROM runs WHERE status IN ('queued','running','waiting_provider','cancel_requested')) < 50
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_has_run_capacity(text,text) FROM PUBLIC;
-- +goose Down
DROP FUNCTION jarvis_has_run_capacity(text,text);

#!/bin/sh
# Remove the projects the browser tests create. The API can only archive a
# project, so each test run would otherwise leave an archived "Website access
# E2E <timestamp>" card in Project Overview. Only archived projects whose title
# matches the test's exact naming are deleted; nothing else is touched.
# Local development only: it talks to the Docker Postgres container.
set -eu
container="${RORI_E2E_DB_CONTAINER:-paro-postgres-1}"
if ! docker inspect -f '{{.State.Running}}' "$container" 2>/dev/null | grep -q true; then
  echo "purge-e2e-projects: database container $container is not running; nothing removed" >&2
  exit 0
fi
docker exec -i "$container" psql -U postgres -d paro -v ON_ERROR_STOP=1 -Atq <<'SQL'
with removed as (
  delete from projects
  where status = 'archived' and title ~ '^Website access E2E [0-9]+$'
  returning 1
)
select 'removed ' || count(*) || ' archived end-to-end test project(s)' from removed;
SQL

#!/bin/sh
set -eu

name="paro-go-coverage-$$"
password="coverage"
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; }
trap cleanup EXIT INT TERM

docker run --rm -d --name "$name" \
  -e POSTGRES_PASSWORD="$password" \
  -e POSTGRES_DB=paro \
  -p 127.0.0.1::5432 \
  postgres:16.10-alpine >/dev/null

ready=0
for _ in $(seq 1 30); do
  # The image's temporary startup server can report ready before POSTGRES_DB
  # exists. Require a real query against the test database before granting roles.
  if docker exec "$name" pg_isready -U postgres -d paro >/dev/null 2>&1 &&
    docker exec "$name" psql -U postgres -d paro -v ON_ERROR_STOP=1 -Atqc 'SELECT 1' >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
test "$ready" -eq 1
docker exec "$name" psql -U postgres -d paro -v ON_ERROR_STOP=1 -c "CREATE ROLE jarvis LOGIN PASSWORD '$password' NOSUPERUSER NOBYPASSRLS" >/dev/null

port=$(docker port "$name" 5432/tcp | sed -E 's/.*:([0-9]+)$/\1/' | head -1)
test -n "$port"

packages=$(go list ./... | grep -v '/web/node_modules/')
# Instrument every production package for every test binary. API and lifecycle
# tests deliberately exercise repository, identity, and resilience packages;
# package-local coverage would discard that evidence and under-report the code
# paths operators actually use. Each package receives an isolated database so
# unfinished runs in one integration suite cannot consume another suite's
# concurrency allowance. The profiles are merged by block after all tests pass.
profile_dir=$(mktemp -d)
trap 'rm -rf "$profile_dir"; cleanup' EXIT INT TERM
index=0
for package in $packages; do
  # The recovery inspector deliberately refuses live-looking database names.
  # Every package gets its own disposable, explicitly isolated database.
  database="rori_restore_coverage_${index}"
  docker exec "$name" createdb -U postgres "$database"
  TEST_DATABASE_URL="postgres://postgres:${password}@127.0.0.1:${port}/${database}?sslmode=disable" \
  JARVIS_DB_PASSWORD="$password" \
    go test -race -p 1 -timeout 180s -count=1 -coverpkg=./... -coverprofile="$profile_dir/${index}.out" "$package"
  # Retain profiles, not disposable databases. Keeping every migrated database
  # until the end can exhaust a small developer disk without improving coverage.
  docker exec "$name" dropdb -U postgres --force "$database"
  index=$((index+1))
done

python3 - "$profile_dir" coverage.out <<'PY'
import glob
import os
import sys

source, destination = sys.argv[1:]
blocks = {}
for path in glob.glob(os.path.join(source, "*.out")):
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("mode:"):
                continue
            location, statements, count = line.rsplit(" ", 2)
            key = (location, statements)
            blocks[key] = max(blocks.get(key, 0), int(count))
with open(destination, "w", encoding="utf-8") as handle:
    handle.write("mode: set\n")
    for (location, statements), count in sorted(blocks.items()):
        handle.write("{} {} {}\n".format(location, statements, count))
PY

total=$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%", "", $3); print $3}')
printf 'Go statement coverage: %s%%\n' "$total"
awk -v total="$total" 'BEGIN { if (total + 0 < 65) { printf "coverage %.1f%% is below 65%% gate\n", total > "/dev/stderr"; exit 1 } }'

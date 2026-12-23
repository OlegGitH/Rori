#!/bin/sh
set -eu
umask 077
mkdir -p .backup
chmod 700 .backup
stamp=$(date -u +%Y%m%dT%H%M%SZ)
target=".backup/paro-$stamp.sql.gz"
raw="$target.tmp"
trap 'rm -f "$raw"' EXIT INT TERM
docker compose exec -T postgres pg_dump --username postgres --dbname paro --clean --if-exists > "$raw"
gzip -c "$raw" > "$target"
chmod 600 "$target"
rm -f "$raw"
trap - EXIT INT TERM
echo "$target"

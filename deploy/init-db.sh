#!/bin/sh
set -eu
psql -v ON_ERROR_STOP=1 --username postgres --dbname postgres --set=app_password="$JARVIS_DB_PASSWORD" <<'SQL'
CREATE ROLE jarvis LOGIN PASSWORD :'app_password';
CREATE DATABASE paro;
CREATE DATABASE temporal;
CREATE DATABASE temporal_visibility;
SQL

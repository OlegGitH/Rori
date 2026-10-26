#!/bin/sh
set -eu
for db in temporal temporal_visibility; do
  kind=temporal
  if [ "$db" = temporal_visibility ]; then kind=visibility; fi
  temporal-sql-tool --plugin postgres12 --ep postgres -u postgres -p 5432 --db "$db" setup-schema -v 0.0
  temporal-sql-tool --plugin postgres12 --ep postgres -u postgres -p 5432 --db "$db" update-schema -d "/etc/temporal/schema/postgresql/v12/$kind/versioned"
done

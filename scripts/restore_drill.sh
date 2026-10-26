#!/bin/sh
# This command creates paid cloud resources. Prepare/review the inputs first.
set -eu
: "${RESTORE_ALLOW_CLOUD_MUTATIONS:?set to 1 only after approving this isolated drill and spend}"
test "$RESTORE_ALLOW_CLOUD_MUTATIONS" = 1
: "${GCP_PROJECT:?required}"
: "${GCP_DRILL_REGION:=europe-west4}"
: "${GCP_SOURCE_INSTANCE:?required}"
: "${GCP_DRILL_INSTANCE:?required}"
: "${RESTORE_POINT:?RFC3339 restore point required}"
case "$GCP_DRILL_INSTANCE" in rori-restore-*) ;; *) echo 'Use an isolated rori-restore- instance' >&2; exit 2;; esac
test "$GCP_DRILL_INSTANCE" != "$GCP_SOURCE_INSTANCE"
python3 - <<'PYPOINT'
import os,datetime
point=datetime.datetime.fromisoformat(os.environ['RESTORE_POINT'].replace('Z','+00:00'))
assert point.tzinfo is not None, 'Restore point requires timezone'
PYPOINT
started=$(date +%s)
case "${RESTORE_DRILL_PHASE:-verify}" in
clone)
gcloud sql instances clone "$GCP_SOURCE_INSTANCE" "$GCP_DRILL_INSTANCE" --project "$GCP_PROJECT" --point-in-time "$RESTORE_POINT"
echo "Clone prepared only. Map the copied database to the isolated name, bind its private credential, then run RESTORE_DRILL_PHASE=verify. No recovery gate has passed."
exit 0
;;
verify) ;;
*) echo 'Use RESTORE_DRILL_PHASE=clone or verify' >&2; exit 2;;
esac
: "${RESTORE_SOURCE_DATABASE:?required original source database name}"
: "${JARVIS_IMAGE_DIGEST:?required immutable image}"
: "${DRILL_DATABASE_URL_SECRET:?required isolated recovery database credential}"
: "${DRILL_DATABASE_SECRET_VERSION:?required numeric version}"
: "${DRILL_DATABASE_CA_SECRET:?required isolated recovery CA bundle}"
: "${DRILL_DATABASE_CA_VERSION:?required numeric CA version}"
: "${DRILL_BASELINE_SECRET:?required frozen source snapshot, generated with restorecheck snapshot}"
: "${DRILL_BASELINE_VERSION:?required numeric version}"
: "${RESTORE_EXPECT_DATABASE:?required isolated rori_restore_ database name}"
: "${DRILL_SERVICE_ACCOUNT:?required recovery service identity}"
: "${DRILL_NETWORK:?required private network}"
: "${DRILL_SUBNET:?required recovery subnet}"
case "$RESTORE_EXPECT_DATABASE" in rori_restore_?*) ;; *) echo 'Use an isolated rori_restore_ database' >&2; exit 2;; esac
python3 - <<'PYVERIFY'
import os,re
assert re.fullmatch(r'.+@sha256:[0-9a-f]{64}',os.environ['JARVIS_IMAGE_DIGEST']), 'Pin an immutable image digest'
for key in ['DRILL_DATABASE_SECRET_VERSION','DRILL_BASELINE_VERSION','DRILL_DATABASE_CA_VERSION']:
 assert re.fullmatch(r'[1-9][0-9]*',os.environ[key]), 'Pin numeric secret versions'
PYVERIFY
# The operator must map the new instance's copied application database to the
# explicitly isolated database and populate the scoped drill credential first.
# Never run migrate: changing a restored schema would contaminate the evidence.
gcloud run jobs deploy "$GCP_DRILL_INSTANCE-check" --project "$GCP_PROJECT" --region "$GCP_DRILL_REGION" \
  --image "$JARVIS_IMAGE_DIGEST" --command /app/restorecheck --args verify \
  --service-account "$DRILL_SERVICE_ACCOUNT" --network "$DRILL_NETWORK" --subnet "$DRILL_SUBNET" --vpc-egress private-ranges-only \
  --max-retries 0 --task-timeout 300s \
  --set-env-vars "JARVIS_ENV=production,RESTORE_BASELINE_FILE=/var/run/rori/restore/baseline.json,RESTORE_EXPECT_DATABASE=${RESTORE_EXPECT_DATABASE},RESTORE_POINT=${RESTORE_POINT},RESTORE_SOURCE_INSTANCE=${GCP_SOURCE_INSTANCE},RESTORE_SOURCE_DATABASE=${RESTORE_SOURCE_DATABASE}" \
  --set-secrets "DATABASE_URL=${DRILL_DATABASE_URL_SECRET}:${DRILL_DATABASE_SECRET_VERSION},/var/run/rori/database-ca/ca.pem=${DRILL_DATABASE_CA_SECRET}:${DRILL_DATABASE_CA_VERSION},/var/run/rori/restore/baseline.json=${DRILL_BASELINE_SECRET}:${DRILL_BASELINE_VERSION}" \
  --execute-now --wait
ended=$(date +%s)
echo "Database structure/count inspection portion finished in $((ended-started))s."
echo "Recovery is NOT certified: verify actual KMS decryption, Temporal reconciliation, tenant isolation and an authenticated workflow, then measure service RPO/RTO."

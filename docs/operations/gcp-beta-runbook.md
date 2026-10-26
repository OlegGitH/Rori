# GCP private beta runbook

## Certified envelope

- 25 invited organizations
- 250 active users
- 50 concurrent Temporal workflows
- 20 concurrent provider requests
- API read p95 below 500 ms
- mutation/submission p95 below 1 second, excluding model execution
- under 1% unexpected errors
- RPO at most 15 minutes and RTO at most 60 minutes

## Release order

1. Build once and record each container digest.
2. Run SAST, dependency/secret/image scans, SBOM, unit, race, integration, browser, replay, and tenant isolation tests.
3. Apply Terraform in staging and add Secret Manager versions through the protected operator workflow.
4. Run `jarvisd migrate` with the migration identity.
5. If upgrading the local vault, run `jarvisd reencrypt-credentials` with the old key mounted only for that job and `JARVIS_KMS_KEY` set. Destroy the job and revoke old-key access after count verification.
6. Deploy API and workers. New submissions use `JarvisRunV2`; keep v1 registered until Temporal reports no open legacy histories.
7. Run two-organization security tests, restore drill, certified load, and 24-hour soak.
8. Complete independent grey-box penetration test and focused retest.
9. Shift a small invited canary through the global load balancer, then expand invitations.

## Region failover

1. Declare the incident and freeze deployments.
2. Record the last healthy database timestamp and active Temporal workflow count.
3. Promote the `europe-west4` Cloud SQL DR replica. Create/update the database connection secret.
4. Confirm KMS and Secret Manager access for DR runtime identities.
5. Start the predeployed DR revisions at the recorded image digests.
6. Move load-balancer backends to DR and verify `/healthz` plus authenticated `/v1/auth/me`.
7. Run the Temporal/PostgreSQL reconciler, then inspect queued, running, waiting-provider, and cancel-requested work.
8. Run tenant-isolation, credential decryption, record-count, and one canary workflow checks.
9. Record achieved RPO/RTO. Do not fail back until a new replica and a tested reversal plan exist.

## Quarterly restore gate

Restore to an isolated project/network. Never attach the exercise instance to production traffic. Measure from declared incident time until authenticated read/write and a recovered workflow succeed. Fail the release gate if either data loss exceeds 15 minutes or service recovery exceeds 60 minutes.

## Evidence retained

Keep Terraform plan, image digest, migration output, backup/PITR timestamp, Temporal namespace state, record counts, RLS audit, credential check, recovered workflow ID, measured RPO/RTO, and operator/approver identities with the release record.

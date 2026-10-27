# Private Terraform state bootstrap

This separate root prepares the state bucket, its KMS key and explicit writers.
It has not been applied. The platform root uses the GCS backend only after the
approved bucket exists and state migration has been reviewed.

The bucket enforces private uniform access, versioning, seven-day soft deletion,
CMEK and destruction protection. The Cloud Storage service agent receives key
use; named deployment service accounts/groups receive bucket object access.
There is no bucket retention lock: it would prevent deleting Terraform's lock
objects. Keep state and key permissions separate from application identities.

1. Obtain the approved project, bucket name, writer identities and spend ceiling.
2. Initialize this root locally with `terraform init -backend=false` for mock
   tests. Keep its real bootstrap state private and back it up separately.
3. Review a real plan, then apply only the approved plan. Record bucket IAM,
   KMS access, versioning and recovery checks against the actual service.
4. Copy `../backend.gcs.tfbackend.example` to a private `.tfbackend` file using
   the outputs. Authenticate with ADC/workload identity; do not add token/key
   fields to that file or commit it.
5. Back up any existing platform state. Run the reviewed
   `terraform init -migrate-state -backend-config=/private/path/state.tfbackend`
   from the platform root. Compare lineage/serial and resources, prove locking
   from two clients, and recover an older object version in isolation.
6. Protect the bootstrap state and retain old KMS key versions. Do not delete a
   key used by any retained state generation.

Local mock plans prove configuration contracts only. They do not prove remote
locking, service permissions, data recovery or a successful state migration.

References: [Terraform GCS backend](https://developer.hashicorp.com/terraform/language/backend/gcs),
[Cloud Storage versioning](https://cloud.google.com/storage/docs/object-versioning),
[soft deletion](https://cloud.google.com/storage/docs/soft-delete).

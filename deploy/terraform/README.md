# Experimental: Rori on Google Cloud

**This configuration has never been applied to a real project.** It is
checked only with validation and mock plans, and it is specific to Google Cloud. The supported
installation is Docker Compose on one host. Read it as a starting point, review
every resource and its cost, and expect to change it.

This root provisions the private network, primary and DR subnets, Cloud SQL Enterprise Plus HA with PITR and a cross-region replica, HA Memorystore, KMS keys, Secret Manager containers, least-privilege runtime identities, two Cloud Run services in both regions, a two-instance Cloud Run worker pool, and the Cloud Armor policy. The web identity can read only the two AuthKit secrets; the API, worker, and migration identities receive separate database, Temporal, WorkOS, and KMS grants.

Provider/WorkOS/Temporal secret **values**, identity resources, namespace creation and DNS are controlled outside this root; the HTTPS load balancer and Cloud Armor attachment are included. Infrastructure-generated values such as Redis AUTH still enter Terraform state. Treat every state generation as sensitive: use the private, versioned, CMEK-protected backend prepared by [state-bootstrap](state-bootstrap/README.md). Add approved secret versions before releasing traffic. Pin every image by digest as shown in `terraform.tfvars.example`.

```bash
terraform init -backend-config=/private/path/state.tfbackend
terraform fmt -check
terraform validate
terraform plan -var-file=production.tfvars
```

Run the migration job using the migration service account before you shift API traffic. DR services stay at zero minimum instances until a declared failover.

Local validation uses `terraform init -backend=false`, then `validate` and mock
`test` runs. It never proves remote state locking, IAM, key access or a cloud
deployment.

Rori's release workflow publishes images to GHCR. It does not deploy, run this
migration job, or sign images for the Binary Authorization policy this
configuration requires; those steps are yours.

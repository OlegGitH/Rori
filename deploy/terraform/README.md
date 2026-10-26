# JARVIS GCP beta platform

This root provisions the private network, primary and DR subnets, Cloud SQL Enterprise Plus HA with PITR and a cross-region replica, HA Memorystore, KMS keys, Secret Manager containers, least-privilege runtime identities, four Cloud Run services in both regions, a two-instance Cloud Run worker pool, and the Cloud Armor policy. The web identity can read only the two AuthKit secrets; the API, worker, and migration identities receive separate database, Temporal, WorkOS, and KMS grants.

Secret **values**, WorkOS resources, Temporal Cloud namespace creation, and DNS are controlled outside this state; the HTTPS load balancer and Cloud Armor attachment are included. This keeps authentication and recovery credentials out of Terraform state. Add secret versions before releasing traffic. Pin every image by digest as shown in `terraform.tfvars.example`.

```bash
terraform init
terraform fmt -check
terraform validate
terraform plan -var-file=production.tfvars
```

The release workflow must run the migration job using the migration service account before shifting API traffic. DR services stay at zero minimum instances until a declared failover.

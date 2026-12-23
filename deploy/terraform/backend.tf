# Initialize with -backend=false for local validation/mock tests. The approved
# state bucket must exist before init -migrate-state with an operator's config.
terraform {
  backend "gcs" {}
}

mock_provider "google" {}
variables {
  project_id    = "rori-state-fixture"
  bucket_name   = "rori-state-fixture-private"
  state_writers = ["serviceAccount:terraform@rori-state-fixture.iam.gserviceaccount.com"]
}
run "private_encrypted_recoverable_state" {
  command = plan
  assert {
    condition     = google_storage_bucket.state.public_access_prevention == "enforced" && google_storage_bucket.state.uniform_bucket_level_access && !google_storage_bucket.state.force_destroy
    error_message = "State cannot be public, ACL-controlled or forcibly destroyed."
  }
  assert {
    condition     = google_storage_bucket.state.versioning[0].enabled && google_storage_bucket.state.soft_delete_policy[0].retention_duration_seconds == 604800
    error_message = "State needs versioning and a bounded recovery window."
  }
  assert {
    condition     = google_kms_crypto_key.state.rotation_period == "7776000s" && google_storage_bucket_iam_member.writers["serviceAccount:terraform@rori-state-fixture.iam.gserviceaccount.com"].role == "roles/storage.objectAdmin"
    error_message = "State writers and key rotation must remain explicit."
  }
}
run "public_writer_denied" {
  command = plan
  variables { state_writers = ["allUsers"] }
  expect_failures = [var.state_writers]
}

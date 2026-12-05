# Every Saturday, verify the backups in the datastore "main" that weren't verified in the
# last 30 days.
resource "pbs_verify_job" "main" {
  id             = "verify-main"
  store          = "main"
  schedule       = "sat 05:00"
  outdated_after = 30
}

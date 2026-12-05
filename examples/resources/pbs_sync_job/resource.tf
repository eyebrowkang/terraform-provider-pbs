# Every hour, pull the VM backups of the remote's datastore "main" into the local datastore
# "offsite", at up to 50 MiB/s. The remote is in the pbs_remote example.
resource "pbs_sync_job" "offsite" {
  id           = "pull-offsite"
  store        = "offsite"
  remote       = pbs_remote.offsite.name
  remote_store = "main"
  schedule     = "hourly"
  group_filter = ["type:vm"]
  rate_in      = "50 MiB"
}

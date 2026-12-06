# Every day, prune the backups in the datastore "main", keeping the last 3 and 7 daily,
# 4 weekly and 6 monthly ones.
resource "pbs_prune_job" "main" {
  id           = "prune-main"
  store        = "main"
  schedule     = "daily"
  keep_last    = 3
  keep_daily   = 7
  keep_weekly  = 4
  keep_monthly = 6
}

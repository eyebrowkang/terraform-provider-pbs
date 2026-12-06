# A datastore in /mnt/datastore/main, such as a mounted ZFS dataset, with garbage collection
# every day.
resource "pbs_datastore" "main" {
  name        = "main"
  path        = "/mnt/datastore/main"
  gc_schedule = "daily"
}

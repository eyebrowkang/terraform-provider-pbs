# A datastore for PVE clusters, with a namespace for a site and one for a cluster in it.
resource "pbs_datastore" "pve" {
  name = "pve"
  path = "/mnt/datastore/pve"
}

resource "pbs_namespace" "site" {
  store = pbs_datastore.pve.name
  ns    = "berlin"
}

resource "pbs_namespace" "cluster" {
  store = pbs_datastore.pve.name
  ns    = "${pbs_namespace.site.ns}/cluster1"
}

# The user that a PVE cluster backs up as, with an API token (pbs_api_token).
resource "pbs_user" "pve" {
  userid  = "pve@pbs"
  comment = "PVE cluster"
}

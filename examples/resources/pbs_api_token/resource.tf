# The token that a PVE cluster backs up with. Its secret goes into PVE's storage
# configuration; changing secret_version gives the token a new one.
resource "pbs_user" "pve" {
  userid = "pve@pbs"
}

resource "pbs_api_token" "backup" {
  tokenid        = "${pbs_user.pve.userid}!backup"
  comment        = "PVE cluster"
  secret_version = 1
}

output "pve_token_secret" {
  value     = pbs_api_token.backup.secret
  sensitive = true
}

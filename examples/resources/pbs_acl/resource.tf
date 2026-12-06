# The token that a PVE cluster backs up with may back up to the datastore "main".
# A token has at most its user's privileges, so the user needs the role too.
resource "pbs_user" "pve" {
  userid = "pve@pbs"
}

resource "pbs_api_token" "backup" {
  tokenid = "${pbs_user.pve.userid}!backup"
}

resource "pbs_acl" "user" {
  path    = "/datastore/main"
  auth_id = pbs_user.pve.userid
  role    = "DatastoreBackup"
}

resource "pbs_acl" "backup" {
  path    = "/datastore/main"
  auth_id = pbs_api_token.backup.tokenid
  role    = "DatastoreBackup"
}

variable "offsite_token_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

# The offsite PBS, which sync jobs pull from as the API token sync@pbs!main. Changing the
# token's secret takes a new password_wo_version.
resource "pbs_remote" "offsite" {
  name                = "offsite"
  host                = "pbs.example.com"
  auth_id             = "sync@pbs!main"
  password_wo         = var.offsite_token_secret
  password_wo_version = 1
  fingerprint         = "64:d3:ff:3a:50:38:53:5a:9c:1c:da:5f:2b:5e:b1:e5:61:0c:e4:4f:e5:2d:e0:6c:63:1a:3c:4f:e0:3d:5c:b5"
}

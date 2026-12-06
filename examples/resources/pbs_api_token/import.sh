# The ID is the token's ID. An imported token has no secret in the state until
# secret_version is set, which gives it a new one.
terraform import pbs_api_token.backup pve@pbs!backup

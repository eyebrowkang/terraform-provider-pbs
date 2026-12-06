# Changelog

Every user-visible change, by release. Before 1.0, a release may change resources without
migrating the state; its notes then say what to import again.

## v0.1.0 (2026-12-06)

The first release, for PBS 4 and Terraform 1.11 or later.

Resources:

- `pbs_datastore`: a datastore's configuration. Destroying it keeps the data and the jobs
  and ACL entries on it; `reuse_datastore` takes an existing datastore directory back.
- `pbs_namespace`: a namespace. Destroying it never deletes backups, and it's refused when
  the namespace has child namespaces, which PBS would delete with it.
- `pbs_user`: a user, without a password: users that only use API tokens don't need one.
- `pbs_api_token`: an API token. Its secret is in the state; changing `secret_version`
  gives the token a new secret in place.
- `pbs_acl`: one ACL entry for a user or an API token.
- `pbs_prune_job`, `pbs_verify_job`, `pbs_sync_job`: the scheduled jobs.
- `pbs_remote`: another PBS that sync jobs pull from or push to. Its password is
  write-only (`password_wo`).

Every resource can be imported.

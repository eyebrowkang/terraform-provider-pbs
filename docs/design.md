# Design

English | [简体中文](design.zh-CN.md)

This document describes what the provider manages, how its resources behave and what it
leaves out on purpose. Read it before adding a resource or an attribute. A change that
contradicts it updates this document first.

## Goal

The provider manages the configuration of a
[Proxmox Backup Server](https://www.proxmox.com/en/products/proxmox-backup-server/overview)
through its REST API. It covers the objects an administrator creates, changes and removes
over time:

- datastores (their configuration, not the data in them) and namespaces;
- users, API tokens and ACL entries;
- prune, verify and sync jobs, and the remotes that sync jobs use.

Notification targets and matchers, metric servers, traffic control, S3 endpoints and realms
are added when someone uses them.

It doesn't manage:

- The host: installation, disks and file systems, network, DNS, time, APT repositories,
  subscription, upgrades and certificates. They change files on the host and belong to a
  configuration management tool such as Ansible.
- Backup data: snapshots, backup groups and restores. The provider never deletes backup data
  ([Backup data](#backup-data)).
- One-off operations: running a job now, garbage collection, verification, mounting a
  removable datastore.
- Tape.

The provider supports PBS 4 and Terraform 1.11 or later (write-only attributes). Its users are
its author's PBS servers. A resource or an attribute is added when one of them needs it.

## Resources

The first resources are:

| Resource | PBS object | Import ID |
|---|---|---|
| `pbs_datastore` | `/config/datastore/{name}` | `main` |
| `pbs_namespace` | a namespace of a datastore | `main/lion` (datastore, then the namespace path) |
| `pbs_user` | `/access/users/{userid}` | `pve@pbs` |
| `pbs_api_token` | `/access/users/{userid}/token/{name}` | `pve@pbs!backup` |
| `pbs_acl` | one ACL entry: path, auth ID, role | `/datastore/main:pve@pbs!backup:DatastoreBackup` |
| `pbs_prune_job` | `/config/prune/{id}` | `prune-main` |
| `pbs_verify_job` | `/config/verify/{id}` | `verify-main` |
| `pbs_sync_job` | `/config/sync/{id}` | `sync-main` |
| `pbs_remote` | `/config/remote/{name}` | `offsite` |

There are no data sources yet.

## Principles

### One resource per PBS object

- A resource is one object of PBS's API. Its name is PBS's term, its attributes are the API's
  properties in snake case: `keep-daily` is `keep_daily`.
- Values keep PBS's formats. A schedule is a calendar event (`daily`, `sat 05:00`), a token
  is `user@realm!name`.
- There are no resources that combine several objects. Giving a PVE cluster access to a
  datastore is a Terraform module with a user, a token, ACL entries and namespaces.
- The import ID is PBS's own identifier of the object. An ACL entry has none, so its import
  ID joins path, auth ID and role with `:`, which none of them can contain.

### The configuration is complete for what it covers

- An attribute that isn't set means PBS's default. Removing an attribute from the
  configuration clears it on PBS with the API's `delete` parameter. The old value isn't
  kept.
- PBS returns only the properties that are set (checked for each object), so attributes are
  `Optional`. `Computed` is only for values that PBS generates, such as a token's secret.
- A boolean has PBS's default as its default and is never null; if the API names no default,
  it's `false`, as PBS reads it. PBS doesn't always keep a boolean set to its default (it drops
  a prune job's `disable = false`), so the provider writes the default by clearing the
  property and reads a property that isn't set as the default.
- Some properties can't be cleared with `delete`, but PBS stores them as unset when they're
  written with their default, such as a user's `enable` (`true`) and `expire` (`0`). They work
  like booleans: the attribute has the default and is never null, and the provider clears the
  property by writing the default.
- A parameter of create that only changes how the object is created, such as a datastore's
  `reuse-datastore`, is an attribute with PBS's default. PBS doesn't keep it, so the state
  keeps the configured value. Removing it from the configuration later keeps the state's
  value, so the plan has no change; changing it changes nothing on PBS and doesn't replace
  the object.
- An update sends every attribute the resource manages: the values that are set, and
  `delete` for the ones that aren't. After the update the object is what the plan showed.
- PBS properties that the provider doesn't model are never sent and stay as they are.
  The conformance test lists each of them with the reason ([Testing](#testing)).
- After each create and update the provider reads the object back and stores what PBS
  returned.

The provider doesn't send PBS's `digest`. PBS computes it over the whole configuration file,
so all prune jobs share one digest. With the digest from the plan, the second of two prune
job updates in one apply would fail.

### Backup data

- Destroying a `pbs_datastore` removes its configuration. The provider never sets
  `destroy-data`, so chunks and snapshots stay on disk. A new `pbs_datastore` with
  `reuse_datastore = true` takes them back: PBS refuses to create a datastore in a
  non-empty directory otherwise.
- It sets `keep-job-configs`, which also keeps the ACL entries on the datastore. Jobs and ACL
  entries are other resources and are removed by their own destroy.
- Destroying a `pbs_namespace` never sets `delete-groups`. PBS refuses to remove a namespace
  that holds backups, and the provider reports PBS's error. It also refuses to remove a
  namespace that has child namespaces: PBS would remove the empty ones with it, and they
  may be other resources. PBS lists only the namespaces that the token may see, so the
  provider also refuses unless the token has `Datastore.Audit`, `Datastore.Modify` or
  `Datastore.Backup` on the namespace, propagated, and no ACL entry below the namespace is for
  the token or its user: such an entry could take those privileges away again. Reading the
  ACL entries needs `Sys.Audit` on `/access/acl`, so destroying a namespace needs it too.
- Deleting backup data is the administrator's step, in the web interface or with
  `proxmox-backup-manager`.

### API only, API tokens only

- Everything goes through `/api2/json`. Whatever the API can't do isn't the provider's
  business. There's no SSH and no file on the host.
- The provider authenticates with an API token. There's no password or ticket login.
- TLS is checked against the system's CAs or against the certificate's SHA-256 fingerprint,
  the same way PVE connects to PBS. There's no option to skip the check.
- The documentation of each resource lists the privileges it needs.

### Secrets

- Secrets that the configuration gives to PBS, such as a remote's password, are write-only
  attributes and never reach the plan or the state. A change is made by changing the
  matching version attribute: `password_wo` goes with `password_wo_version`. Errors about a
  secret, such as a failed validation, don't repeat it.
- PBS generates a token's secret when it creates the token and returns it only then. It has
  to be in the state to be used, as a `Sensitive` attribute. State with token secrets has to
  be stored encrypted.
- A token's secret is renewed in place with PBS's `regenerate` when `secret_version`
  changes. Replacing the token instead would lose its ACL entries: PBS
  deletes them with the token.

### Errors

- Values are validated at plan time where the API schema allows it: patterns, ranges and
  enumerations.
- Error messages keep PBS's own text.
- PBS mostly answers a request for a missing object with HTTP 400 and a message; some
  deletes answer 404. Before removing an object from the state, the provider confirms that
  it's gone by listing the objects. It doesn't match the message text.
- Creating and deleting a datastore run as PBS tasks. The provider waits for the task, for up to
  30 minutes. The request itself succeeds even when the task then fails (for example on a
  non-empty directory), so the task's result decides. A failed task reports its status and
  the last lines of its log.

### Versions

- The provider reads PBS's version when it connects and fails on a major version it doesn't
  support.
- Before 1.0, a release may change resources without migrating the state; the change notes
  say what to import again. From 1.0 on, the provider migrates the state it changes.

## Guarantees and limits

- Changes made outside Terraform to modeled attributes show up as drift and are undone by the
  next apply. Properties that aren't modeled are left alone.
- Between plan and apply the provider doesn't check whether the object changed. The update
  writes what the plan showed.
- Terraform applies resources in parallel. PBS locks its configuration files on each write,
  and the provider doesn't send `digest`, so parallel writes don't conflict. The exception is
  creating a datastore: PBS holds the datastores' lock until the task ends, which can take
  minutes on slow disks, and other writes wait only 10 seconds for it. The provider writes
  one datastore at a time; another client writing datastores meanwhile may still time out.
- Deleting a user in PBS deletes its tokens and their ACL entries, but not the user's own ACL
  entries. With `pbs_acl` resources that refer to the user, Terraform destroys them first.
- Deleting an ACL entry that doesn't exist succeeds, so destroying a `pbs_acl` whose token
  was already deleted doesn't fail.
- PBS accepts jobs and ACL entries that refer to a datastore or remote that doesn't exist, and
  API tokens of a user that doesn't exist. The provider doesn't check either: references
  between resources give Terraform the order.
- A namespace attribute (`ns`) can't be empty. Leaving it unset means the root namespace:
  PBS keeps an empty namespace on create but drops or ignores it on update.
- A list, such as a sync job's `group_filter`, can't be empty. Leaving it unset means none,
  which is how PBS keeps it.
- A sync job's group filter can't start with `include:`, which PBS accepts but drops.
- A comment can't be empty or start or end with whitespace. PBS keeps a comment as written
  on create, but on update it trims the comment and drops it if that leaves it empty.
- `pbs_user` doesn't set passwords. Users that only use API tokens don't need one, and a
  person sets their own.
- Token secrets are in the state.

## Code layout

```text
internal/pbs/            API client: HTTP, authentication, TLS, errors, tasks; a file per area
internal/provider/       provider configuration and resource registration
internal/resources/<x>/  one package per resource: schema, conversion, CRUD, import, tests
internal/conformance/    the check against PBS's API schema
```

- The provider uses the Terraform Plugin Framework (protocol 6) only.
- `internal/pbs` doesn't import Terraform packages. It takes and returns Go types. The
  resources convert between them and the Terraform model.
- Behavior that every resource shares (the update with `delete`, the read-back, the absence
  check, waiting for tasks) is written once. A helper is introduced when the second resource
  needs it.

## Testing

All tests run with Go and Docker, locally and in CI.

- Unit tests cover the conversions and the client, against an `httptest` server.
- The conformance test reads PBS's API schema (`apidoc.js` of the supported PBS version,
  kept in `testdata/`). Each attribute must match a property: name, type, enumeration,
  default, and whether it can be deleted. The properties that aren't modeled are listed
  with the reason. Supporting a new PBS version starts with updating this file.
- Acceptance tests run against a real PBS in a Debian 13 container (`testacc/`), with
  `proxmox-backup-server` pinned to an exact version from Proxmox's repository and the
  repository key checked by its SHA-256. The container runs PBS's two daemons directly,
  without systemd, so it needs no privileges. `testacc/run.sh` starts a new one for each run
  and makes a backup in it with `proxmox-backup-client`, of the same version.
  For each resource the tests cover create, update, clearing attributes, import and destroy,
  and the guarantees above: data kept after destroying a datastore, a namespace with backups
  that can't be destroyed. They also check the PBS behaviors this document relies on, such as
  the status codes for a missing object.
- The examples in the documentation run in the tests.

## Documentation

- The Registry documentation is generated with `tfplugindocs` from the schema descriptions
  and the examples. It says what each resource and attribute is.
- This document says why, and what the provider doesn't do. It's kept in English and in
  Chinese with the same headings.

## Releases

- Versions follow SemVer, with `vX.Y.Z` tags. GoReleaser builds the release and signs the
  checksums with GPG, which the Terraform Registry requires. The provider is published as
  `eyebrowkang/pbs`.
- Every user-visible change has a changelog entry.

## Out of scope

- Host configuration, backup data and one-off operations ([Goal](#goal)).
- SSH or any access to the host besides the API.
- Resources that combine several PBS objects. They're modules.
- Password authentication and skipping TLS verification.
- Checking references between objects that PBS itself accepts.
- Tape drives, changers, media pools and tape jobs.
- Encryption keys, and a sync job's keys (`active-encryption-key`, `associated-key`), for now.
  PBS moves a replaced key into the associated keys, which needs a design of its own.
- PBS versions before 4.

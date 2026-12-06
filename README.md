# Terraform Provider for Proxmox Backup Server

English | [简体中文](README.zh-CN.md)

Manage the configuration of a Proxmox Backup Server with Terraform: datastores, namespaces,
users, API tokens, ACL entries, prune, verify and sync jobs, and remotes. The provider talks
to PBS's REST API only and never deletes backup data.

It supports PBS 4 and Terraform 1.11 or later. The
[documentation](https://registry.terraform.io/providers/eyebrowkang/pbs/latest/docs) describes
each resource; the [design document](docs/design.md) describes how they behave and what the
provider leaves out.

## Usage

```terraform
terraform {
  required_providers {
    pbs = {
      source  = "eyebrowkang/pbs"
      version = "~> 0.1"
    }
  }
}

# The API token comes from the environment variable PBS_API_TOKEN.
provider "pbs" {
  endpoint    = "https://pbs.example.com:8007"
  fingerprint = "16:5a:53:40:09:41:21:10:52:85:c1:95:ec:e9:12:f9:1c:19:69:1f:69:3b:9e:21:af:36:63:65:27:b0:88:28"
}

resource "pbs_namespace" "lion" {
  store = "main"
  ns    = "lion"
}
```

`fingerprint` is the certificate's fingerprint as `proxmox-backup-manager cert info` shows
it. Without it, the certificate must be valid for the system's CAs.

### The provider's API token

The provider authenticates with an API token only. A user for Terraform with the role
`Admin` on `/` can manage everything:

```sh
proxmox-backup-manager user create terraform@pbs
proxmox-backup-manager acl update / Admin --auth-id terraform@pbs
proxmox-backup-manager user generate-token terraform@pbs provider
proxmox-backup-manager acl update / Admin --auth-id 'terraform@pbs!provider'
```

A token has at most its user's privileges, so both need the role. Pass the token as
`terraform@pbs!provider:<secret>` in `PBS_API_TOKEN`. Each resource's documentation lists
the privileges it needs, for a token with less.

### Existing configuration

Bring objects that already exist on PBS under Terraform with `import` blocks; each
resource's documentation gives its import ID. A plan without changes after the import shows
that the configuration matches PBS.

```terraform
import {
  to = pbs_prune_job.main
  id = "prune-main"
}
```

## Development

- `make build`, `make test`: build, and run the unit tests.
- `make testacc`: the acceptance tests, against a new PBS in Docker (`testacc/run.sh`).
- `make lint`: golangci-lint.
- `make docs`: regenerate `docs/` from the schema, `templates/` and `examples/`.

Releases are built by GoReleaser from a `vX.Y.Z` tag ([CHANGELOG.md](CHANGELOG.md)).

## License

[MPL-2.0](LICENSE)

# Proxmox Backup Server 的 Terraform Provider

[English](README.md) | 简体中文

用 Terraform 管理 Proxmox Backup Server 的配置：datastore、namespace、用户、API token、ACL 条目，
prune、verify、sync 任务，以及 remote。provider 只通过 PBS 的 REST API 工作，从不删除备份数据。

支持 PBS 4 和 Terraform 1.11 及以上版本。各资源见
[文档](https://registry.terraform.io/providers/eyebrowkang/pbs/latest/docs)；它们的行为和 provider
有意不管的东西见[设计文档](docs/design.zh-CN.md)。

## 用法

```terraform
terraform {
  required_providers {
    pbs = {
      source  = "eyebrowkang/pbs"
      version = "~> 0.1"
    }
  }
}

# API token 从环境变量 PBS_API_TOKEN 读取。
provider "pbs" {
  endpoint    = "https://pbs.example.com:8007"
  fingerprint = "16:5a:53:40:09:41:21:10:52:85:c1:95:ec:e9:12:f9:1c:19:69:1f:69:3b:9e:21:af:36:63:65:27:b0:88:28"
}

resource "pbs_namespace" "lion" {
  store = "main"
  ns    = "lion"
}
```

`fingerprint` 是证书指纹，格式和 `proxmox-backup-manager cert info` 显示的一样。不设置时，证书要能
通过系统 CA 的校验。

### provider 用的 API token

provider 只用 API token 认证。给 Terraform 建一个用户，在 `/` 上授予 `Admin`，就能管理所有对象：

```sh
proxmox-backup-manager user create terraform@pbs
proxmox-backup-manager acl update / Admin --auth-id terraform@pbs
proxmox-backup-manager user generate-token terraform@pbs provider
proxmox-backup-manager acl update / Admin --auth-id 'terraform@pbs!provider'
```

token 的权限不会超过它的用户，所以两者都要授权。token 以 `terraform@pbs!provider:<secret>` 的形式
放进 `PBS_API_TOKEN`。权限更小的 token 能做什么，见各资源文档列出的所需权限。

### 已有的配置

PBS 上已经存在的对象用 `import` 块交给 Terraform 管理，导入 ID 见各资源的文档。导入后 plan 没有
变更，说明配置和 PBS 一致。

```terraform
import {
  to = pbs_prune_job.main
  id = "prune-main"
}
```

## 开发

- `make build`、`make test`：构建，运行单元测试。
- `make testacc`：验收测试，在 Docker 里起一个新的 PBS（`testacc/run.sh`）。
- `make lint`：golangci-lint。
- `make docs`：从 schema、`templates/` 和 `examples/` 重新生成 `docs/`。

发布由 GoReleaser 按 `vX.Y.Z` tag 构建（[CHANGELOG.md](CHANGELOG.md)）。

## 许可证

[MPL-2.0](LICENSE)

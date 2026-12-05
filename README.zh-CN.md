# Proxmox Backup Server 的 Terraform Provider

[English](README.md) | 简体中文

用 Terraform 管理 Proxmox Backup Server 的配置：datastore、namespace、用户、API token、ACL 条目，
prune、verify、sync 任务，以及 remote。provider 只通过 PBS 的 REST API 工作。

provider 还在设计阶段，暂时不能使用。它会管什么、怎么管，见 [docs/design.zh-CN.md](docs/design.zh-CN.md)。

## 许可证

[MPL-2.0](LICENSE)

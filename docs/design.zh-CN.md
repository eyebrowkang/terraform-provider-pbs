# 设计

[English](design.md) | 简体中文

本文说明这个 provider 管什么、资源怎样工作，以及有意不做的事。添加资源或属性之前先读这里。
与本文矛盾的改动，先改本文。

## 目标

这个 provider 通过 REST API 管理
[Proxmox Backup Server](https://www.proxmox.com/en/products/proxmox-backup-server/overview)
的配置，也就是管理员会随时间创建、修改和删除的对象：

- datastore（它的配置，不是里面的数据）和 namespace；
- 用户、API token 和 ACL 条目；
- prune、verify、sync 任务，以及 sync 任务用的 remote。

通知目标和匹配规则、metrics 服务器、流量控制、S3 endpoint 和认证域，等有人用到时再加。

它不管：

- 主机：安装、磁盘和文件系统、网络、DNS、时间、APT 源、订阅、升级和证书。它们改的是主机上的
  文件，属于 Ansible 这类配置管理工具。
- 备份数据：快照、备份组和恢复。provider 从不删除备份数据（[备份数据](#备份数据)）。
- 一次性操作：立即运行任务、垃圾回收、校验、挂载可移动的 datastore。
- 磁带。

provider 支持 PBS 4 和 Terraform 1.11 及以上（write-only 属性）。它的用户是作者自己的 PBS 服务器，
某台服务器需要时才添加资源或属性。

## 资源

第一批资源：

| 资源 | PBS 对象 | import ID |
|---|---|---|
| `pbs_datastore` | `/config/datastore/{name}` | `main` |
| `pbs_namespace` | datastore 里的一个 namespace | `main/lion`（datastore，然后是 namespace 路径） |
| `pbs_user` | `/access/users/{userid}` | `pve@pbs` |
| `pbs_api_token` | `/access/users/{userid}/token/{name}` | `pve@pbs!backup` |
| `pbs_acl` | 一条 ACL：路径、auth ID、角色 | `/datastore/main:pve@pbs!backup:DatastoreBackup` |
| `pbs_prune_job` | `/config/prune/{id}` | `prune-main` |
| `pbs_verify_job` | `/config/verify/{id}` | `verify-main` |
| `pbs_sync_job` | `/config/sync/{id}` | `sync-main` |
| `pbs_remote` | `/config/remote/{name}` | `offsite` |

暂时没有 data source。

## 原则

### 一个资源对应一个 PBS 对象

- 一个资源就是 PBS API 里的一个对象。资源名用 PBS 的叫法，属性是 API 参数的 snake case 写法：
  `keep-daily` 写成 `keep_daily`。
- 值保持 PBS 的格式。schedule 是 calendar event（`daily`、`sat 05:00`），token 是
  `user@realm!name`。
- 没有组合多个对象的资源。让一个 PVE 集群能访问某个 datastore，是一个 Terraform module，里面有
  用户、token、ACL 条目和 namespace。
- import ID 是 PBS 自己对这个对象的标识。ACL 条目没有标识，它的 import ID 用 `:` 连接路径、
  auth ID 和角色，这三者都不能包含 `:`。

### 配置覆盖到的部分是完整的

- 没有设置的属性就是 PBS 的默认值。从配置里删掉一个属性，会用 API 的 `delete` 参数在 PBS 上清除它，
  不会保留旧值。
- PBS 只返回设置过的参数（每种对象都实测过），所以属性是 `Optional`。`Computed` 只用于 PBS 生成的
  值，例如 token 的 secret。
- 布尔属性的默认值是 PBS 的默认值，永远不是 null；API 没有给出默认值时就是 `false`，PBS 也是
  这样读的。PBS 不一定保存等于默认值的布尔参数（它会丢掉 prune job 的 `disable = false`），所以
  provider 写入默认值时清除这个参数，读到没有设置的参数时当作默认值。
- 有些参数不能用 `delete` 清除，但写入默认值时 PBS 会把它存成未设置，例如用户的 `enable`（`true`）
  和 `expire`（`0`）。它们和布尔属性一样：属性有默认值，永远不是 null，provider 通过写入默认值来
  清除参数。
- 只影响对象如何创建的创建参数，例如 datastore 的 `reuse-datastore`，是默认值为 PBS 默认值的属性。
  PBS 不保存它，所以 state 保存配置的值。之后从配置里删掉它，state 保留原来的值，plan 没有变更；
  修改它不会改变 PBS 上的任何东西，也不会替换对象。
- 更新时发送资源管理的全部属性：设置了的发送值，没设置的放进 `delete`。更新之后，对象就是 plan
  显示的样子。
- provider 没有建模的 PBS 参数从不发送，保持原样。一致性测试列出每一个这样的参数和理由
  （[测试](#测试)）。
- 每次创建和更新之后，provider 都重新读取对象，把 PBS 返回的内容写进 state。

provider 不发送 PBS 的 `digest`。PBS 对整个配置文件计算 digest，所有 prune 任务共用一个。如果带上
plan 时的 digest，同一次 apply 里更新两个 prune 任务，第二个会失败。

### 备份数据

- 销毁 `pbs_datastore` 只删除它的配置。provider 从不设置 `destroy-data`，chunk 和快照留在磁盘上。
  新的 `pbs_datastore` 设置 `reuse_datastore = true` 就能接回它们；不设置的话，PBS 拒绝在非空
  目录里创建 datastore。
- 销毁时设置 `keep-job-configs`，这样 datastore 上的 ACL 条目也会保留。任务和 ACL 条目是别的资源，
  由它们自己的销毁删除。
- 销毁 `pbs_namespace` 从不设置 `delete-groups`。PBS 拒绝删除有备份的 namespace，provider 原样
  报告 PBS 的错误。provider 也拒绝删除有子 namespace 的 namespace：PBS 会把空的子 namespace 一起
  删掉，而它们可能是别的资源。PBS 只列出 token 能看到的 namespace，所以除非 token 在这个 namespace
  上有可传播的 `Datastore.Audit`、`Datastore.Modify` 或 `Datastore.Backup`，并且 namespace 下面
  没有针对这个 token 或它的用户的 ACL 条目（这样的条目可能又收回这些权限），provider 也拒绝删除。
  读取 ACL 条目需要 `/access/acl` 上的 `Sys.Audit`，所以销毁 namespace 也需要它。
- 删除备份数据是管理员自己的操作，在网页界面或用 `proxmox-backup-manager` 完成。

### 只用 API 和 API token

- 所有操作都经过 `/api2/json`。API 做不到的事不归 provider 管。没有 SSH，也不碰主机上的文件。
- provider 用 API token 认证，不支持密码或 ticket 登录。
- TLS 用系统的 CA 校验，或者校验证书的 SHA-256 指纹，和 PVE 连接 PBS 的方式相同。没有跳过校验的
  选项。
- 每个资源的文档列出它需要的权限。

### 密钥

- 配置交给 PBS 的密钥（例如 remote 的密码）是 write-only 属性，不进 plan，也不进 state。要修改，
  就改对应的版本属性：`password_wo` 和 `password_wo_version` 配对。关于密钥的错误信息（例如校验
  失败）不会重复密钥本身。
- token 的 secret 由 PBS 在创建 token 时生成，只返回这一次。它必须在 state 里才能被使用，是
  `Sensitive` 属性。存有 token secret 的 state 要加密保存。
- `secret_version` 改变时，provider 用 PBS 的 `regenerate` 原地更换 token 的 secret。如果改为
  替换 token，它的 ACL 条目会丢失：PBS 删除 token 时会一起删掉它们。

### 错误

- API schema 允许的校验都在 plan 时完成：格式、范围和枚举。
- 错误信息保留 PBS 自己的原文。
- 请求不存在的对象时，PBS 大多返回 HTTP 400 和一条消息，有些删除请求返回 404。provider 把对象
  从 state 中移除之前，先列出对象确认它确实不存在，不靠匹配消息文本。
- 创建和删除 datastore 是 PBS 的任务。provider 等待任务结束，最多 30 分钟。即使任务随后失败（例如
  目录非空），请求本身也会成功，所以以任务的结果为准。任务失败时报告它的状态和日志的最后几行。

### 版本

- provider 连接时读取 PBS 的版本，遇到不支持的大版本就失败。
- 1.0 之前，新版本可以修改资源而不迁移 state，变更说明会写明哪些要重新 import。从 1.0 开始，
  provider 负责迁移它改变的 state。

## 保证与限制

- 在 Terraform 之外修改已建模的属性，会显示为漂移，下一次 apply 会改回来。没有建模的参数不受影响。
- provider 不检查对象在 plan 和 apply 之间是否被改过。更新写入的就是 plan 显示的内容。
- Terraform 并行应用资源。PBS 每次写入都会锁住配置文件，provider 又不发送 `digest`，所以并行写入
  不会冲突。例外是创建 datastore：PBS 一直持有 datastore 配置的锁直到任务结束，在慢速磁盘上可能要
  几分钟，而其他写入只等这个锁 10 秒。provider 一次只写一个 datastore；其他客户端同时写 datastore
  仍可能超时。
- PBS 删除用户时，会删除它的 token 和 token 的 ACL 条目，但不删除用户自己的 ACL 条目。如果有
  `pbs_acl` 资源引用这个用户，Terraform 会先销毁它们。
- 删除不存在的 ACL 条目也会成功，所以 token 已经被删除时，销毁它的 `pbs_acl` 不会失败。
- PBS 接受引用了不存在的 datastore 或 remote 的任务和 ACL 条目，也接受不存在的用户的 API token。
  provider 也不检查：资源之间的引用决定 Terraform 的执行顺序。
- namespace 属性（`ns`）不能是空字符串，不设置就表示根 namespace：PBS 创建时会保存空的
  namespace，更新时却会丢掉或忽略它。
- 列表（例如 sync job 的 `group_filter`）不能为空。不设置就表示没有，PBS 也是这样保存的。
- sync job 的 group filter 不能以 `include:` 开头：PBS 接受它，但保存时会去掉。
- 注释（comment）不能是空字符串，也不能以空白字符开头或结尾。PBS 创建时按原样保存注释，
  更新时却会去掉首尾空白，变成空字符串就删掉。
- `pbs_user` 不设置密码。只用 API token 的用户不需要密码，人的密码由本人设置。
- token 的 secret 在 state 里。

## 代码结构

```text
internal/pbs/            API client: HTTP, authentication, TLS, errors, tasks; a file per area
internal/provider/       provider configuration and resource registration
internal/resources/<x>/  one package per resource: schema, conversion, CRUD, import, tests
internal/conformance/    the check against PBS's API schema
```

- provider 只用 Terraform Plugin Framework（protocol 6）。
- `internal/pbs` 不引用 Terraform 的包，输入和输出都是 Go 类型。资源负责在它们和 Terraform 模型
  之间转换。
- 所有资源共有的行为（带 `delete` 的更新、重新读取、确认对象不存在、等待任务）只写一次。第二个
  资源需要时才提取成公共函数。

## 测试

所有测试只依赖 Go 和 Docker，本地和 CI 都能运行。

- 单元测试覆盖转换逻辑和客户端，客户端对着 `httptest` 服务器测试。
- 一致性测试读取 PBS 的 API schema（所支持 PBS 版本的 `apidoc.js`，放在 `testdata/`）。每个
  属性都必须对应一个参数：名字、类型、枚举、默认值，以及能否删除。没有建模的参数要列出并写明理由。
  支持新的 PBS 版本，从更新这个文件开始。
- 验收测试对着真实的 PBS 运行：Debian 13 容器（`testacc/`），`proxmox-backup-server` 固定为
  Proxmox 仓库里的确切版本，仓库密钥用 SHA-256 校验。容器直接运行 PBS 的两个守护进程，不用 systemd，
  所以不需要特权。`testacc/run.sh` 每次运行都启动一个新容器，并用同一版本的 `proxmox-backup-client`
  在里面做一个备份。每个资源都测试创建、更新、清除属性、
  import 和销毁，以及上面的保证：销毁 datastore 后数据还在、有备份的 namespace 无法销毁。测试也检查
  本文依赖的 PBS 行为，例如对不存在的对象返回的状态码。
- 文档里的示例都在测试中运行。

## 文档

- Registry 文档由 `tfplugindocs` 根据 schema 描述和示例生成，说明每个资源和属性是什么。
- 本文说明为什么，以及 provider 不做什么。本文有英文和中文两份，标题结构相同。

## 发布

- 版本遵循 SemVer，tag 是 `vX.Y.Z`。GoReleaser 构建发布，并用 GPG 签名校验和文件，这是
  Terraform Registry 的要求。provider 以 `eyebrowkang/pbs` 发布。
- 每个用户能看到的变更都有 changelog 条目。

## 不在范围内

- 主机配置、备份数据和一次性操作（[目标](#目标)）。
- SSH，以及 API 以外任何访问主机的方式。
- 组合多个 PBS 对象的资源，它们应该是 module。
- 密码认证和跳过 TLS 校验。
- 检查 PBS 自己都接受的对象间引用。
- 磁带驱动器、换带机、介质池和磁带任务。
- 暂不包括加密密钥，以及 sync job 的密钥（`active-encryption-key`、`associated-key`）。PBS 会把被
  替换的密钥移进关联密钥，这需要单独设计。
- PBS 4 之前的版本。

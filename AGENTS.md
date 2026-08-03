# Resin 项目级协作规则

## 适用范围

本文件适用于整个仓库。用户在当前任务中的明确要求优先于本文件。

Resin 是“官方代码 + 本地二改”的长期维护仓库。默认只修改二改需求及保障其升级、
构建、测试和手工部署所必需的内容，不顺带重构、格式化或修复无关的官方继承代码。

## 仓库事实

- 默认分支是 `master`，不是 `main`。
- `origin` 是 `o87110/Resin`，`upstream` 是 `Resinat/Resin`。
- 只同步官方正式 `vX.Y.Z` Tag，不把 `upstream/master` 的未发布提交作为升级目标。
- 已审核的本地升级基线使用不可移动的 Annotated Tag：`vendor-X.Y.Z`。
- 当前基线的唯一机器可读来源是 `.github/custom-upstream-baseline.env`。
- 当前部署模式是服务器手工部署；GitHub Actions 不负责自动部署生产服务器。

## 授权与安全边界

- “检查、审查、诊断、说明状态”只授权只读操作，不自动授权修改。
- 未经用户明确确认，不执行 `git add`、`git commit`、`git push`、创建或切换分支、
  创建或移动 Tag、创建 Release、推送镜像或触发 Workflow。
- 不操作生产服务器、生产数据库、生产 Secrets 或远程仓库保护规则，除非用户明确授权。
- 生产数据库的 `ALTER`、`INSERT`、`UPDATE`、`DELETE` 和迁移均属于高风险操作；
  必须先备份并获得明确确认。
- 工作区可能包含用户修改；不得覆盖、回滚、清理或混入无关变更。
- 已有 `vendor-*` Tag 不得移动或覆盖；需要修正时创建新的提交或后续版本基线。

## 二改边界

当前二改已经分布在现有 Go Package 和 WebUI 中，不为了目录形式统一而进行大规模迁移。
新增实现应优先使用职责明确的独立文件，并把对官方源文件的接入控制在最小范围。

重点二改包括：

- per-platform proxy token；
- SOCKS4/SOCKS4a 与 SOCKS5 入站；
- HTTP CONNECT、SOCKS 的连接故障转移和诊断链路；
- 平台优先级层级和排除规则；
- 请求日志首字耗时、连接尝试和故障转移字段；
- 与上述能力对应的 API、状态存储和 WebUI。

所有相对官方基线保留的 Vendor 和当前候选树差异登记在
`.github/custom-upstream-delta.tsv`，并分别绑定 Vendor Blob 与 Candidate Blob。官方升级时，
必须把 `.github/upstream-shadowed-sources.tsv` 中命中的路径视为语义冲突，即使 Git 没有
文本冲突也要人工复核，不得仅相信自动合并结果。所有修改、删除或重命名的官方源路径
都必须进入影子映射；仅新增且官方不存在的二改文件可以不映射。

## 官方升级流程

1. 确认工作区、远程、当前 Vendor 基线和官方目标 Tag。
2. `git fetch upstream --tags`，只选择最新正式稳定 Tag。
3. 从 `master` 创建 `upgrade/resinat-vX.Y.Z`。
4. 用 `git merge-base master <official-tag>` 判断历史；存在共同历史时合并准确官方 Tag。
5. 对比上一官方基线与目标 Tag，核对差异台账和影子来源命中。
6. 对 Migration、Schema、实体字段、SQL 和旧库兼容逻辑进行人工审核。
7. 回归二改高风险路径，记录实际命令、结果和未执行项。
8. 经确认后合并回 `master`，创建 Annotated `vendor-X.Y.Z`。
9. 默认不推送分支和 Tag；推送属于单独的高风险确认。

详细流程见 `doc/custom/UPSTREAM_SYNC_CN.md`。每次正式升级在 `.github/upgrades/` 保存记录。

## 数据库边界

重点检查：

- `internal/state/migrations/state/*.sql`；
- `internal/state/migrations/cache/*.sql`；
- `internal/state/migrate.go`、`internal/state/repo_state.go`；
- `internal/requestlog/schema.go` 的启动时补列逻辑；
- 新增模型字段、查询列、默认值、索引和回退兼容性。

State 与 Cache Migration 的编号必须分别连续，每个版本同时具备 `.up.sql` 和
`.down.sql`。官方迁移编号与本地编号冲突时，不覆盖已发布编号，应在审核后顺延。
自动检查和本地测试不得连接或修改生产数据库。

## 验证要求

按改动范围执行最小但充分的验证：

- 所有修改：`git diff --check`；
- 基线与台账：`powershell -ExecutionPolicy Bypass -File scripts/verify-custom-upstream.ps1`；
- Go 修改：相关测试；影响面较大时执行 `go test ./...` 和 `go vet ./...`；
- WebUI 修改：在 `webui` 执行 `npm run build` 和 `npm run lint`；
- Migration/Schema 修改：执行 SQLite 新库和旧库升级测试，并人工复核前向与回退风险；
- 升级任务：复核代理认证、SOCKS4/5、CONNECT、故障转移、平台优先级、排除规则、
  请求日志字段、端点管理和 WebUI。

不得笼统声称“全部通过”。最终报告必须列出实际命令、结果、警告、未执行项及原因。

## 手工服务器部署

当前不建设自动 Release/GHCR/生产部署流水线，checksum、Manifest、GHCR Digest 等发布资产
门禁不是当前必需项。仍需保留最小部署门禁：

- 部署对象绑定准确 `master` Commit 或 `vendor-*` Tag；
- 本地验证完成且结果可追溯；
- 启动前备份 SQLite 数据库和当前可回退程序/配置；
- 核对 `RESIN_AUTH_VERSION`、端点端口映射和其他破坏性配置变化；
- 启动后检查健康状态、Schema 版本和关键代理链路；
- 失败时停止扩散，使用部署前备份回退。

`.github/workflows/release.yml` 是官方继承文件，只允许显式手工触发，不是生产部署入口。
任何恢复自动 Tag 发布的修改都必须单独获得用户确认。GitHub 的 `v*` 会匹配
`vendor-*`，推送 Vendor Tag 前必须检查 Tag 所指提交内部的 Workflow，而不能只检查
当前 `master`。现有 `vendor-1.2.0` 所指提交仍含旧 `v*` 自动发布配置，因此按基线策略
必须保持 `local-only`；未经明确方案不得推送该 Tag。

详细步骤见 `doc/custom/MANUAL_DEPLOYMENT_CN.md`。

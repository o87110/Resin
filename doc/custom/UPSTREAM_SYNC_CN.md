# Resin 官方同步与升级规范

## 目标

本仓库只同步 `Resinat/Resin` 的正式稳定 Tag，在保留本地二改的同时形成可重复验证的
Vendor 基线。未发布的 `upstream/master` 只用于观察，不作为升级目标。

## 引用语义

| 引用 | 含义 |
| --- | --- |
| `master` | 当前二改主线 |
| `upstream/master` | 官方未发布主线 |
| `vX.Y.Z` | 官方正式版本 |
| `upgrade/resinat-vX.Y.Z` | 本次升级现场 |
| `vendor-X.Y.Z` | 已审核并合入 `master` 的本地版本基线 |

当前准确基线记录在 `.github/custom-upstream-baseline.env`。`vendor-*` 必须是 Annotated
Tag 且不可移动；官方 Tag 与 Vendor Tag 不得混用。

## 审计资产

- `.github/custom-upstream-delta.tsv`：准确官方 Tag 到当前候选树的全部保留差异、
  Vendor Blob、Candidate Blob 和保留原因。
- `.github/upstream-shadowed-sources.tsv`：全部已修改、删除或重命名官方源文件到当前
  二改实现的映射；官方升级时必须进行语义移植审核。
- `.github/upgrades/X.Y.Z.md`：每次升级的提交、数据库、测试和上线风险记录。
- `scripts/verify-custom-upstream.ps1`：只读验证当前基线、Tag、差异 Blob、迁移链和
  Release 自动触发状态。

台账同时描述固定 Vendor Tree 和当前候选树。台账自身的 Candidate Blob 使用 `@self`，
Vendor 中不存在的治理文件使用 `@absent`，其他文件必须记录准确 Blob。业务代码或治理
文件变化时都要同步更新 Candidate Blob；形成新 Vendor 基线时再滚动 Vendor Blob。

## 标准升级流程

### 1. 准备

```powershell
git status --short --branch
git remote -v
git fetch upstream --tags
git tag --list "vendor-*"
```

确认最新官方稳定 Tag，不把其后的 `upstream/master` 提交纳入本次升级。

### 2. 建立升级分支

分支操作和 Commit 属于高风险动作，应按会话规则获得确认：

```powershell
git switch master
git switch -c upgrade/resinat-vX.Y.Z
git merge-base master vX.Y.Z
```

存在共同历史时合并准确 Tag；不存在共同历史时只同步官方版本间增量，不使用
`--allow-unrelated-histories` 强行合并。

### 3. 复核二改重叠

```powershell
powershell -ExecutionPolicy Bypass -File scripts/verify-custom-upstream.ps1 `
  -BaseRef vOLD -TargetRef vNEW
```

脚本报告的 Shadow overlap 都需要人工语义审核。重点确认：

- per-platform proxy token 没有被官方认证逻辑旁路；
- SOCKS4/SOCKS4a、SOCKS5 和 HTTP CONNECT 行为保持；
- 连接候选、故障转移、错误分类和请求日志链路保持；
- 平台优先级层级、排除规则及 WebUI/API 保持；
- 官方新增端点、认证或日志能力已与二改组合，而不是二选一。

### 4. 数据库审核

分别比较：

```powershell
git diff --name-status vOLD vNEW -- "internal/state/migrations" `
  "internal/state" "internal/requestlog/schema.go" "internal/model"
```

必须确认：

- State 与 Cache Migration 编号无重复、连续且 up/down 成对；
- 新表、字段、索引、默认值和旧库补列逻辑完整；
- 官方 Migration 编号与本地编号冲突时已顺延，而非覆盖已发布迁移；
- 已验证旧 Schema 前向升级；
- 上线前备份和回退限制已写入升级记录。

不得在升级审查中自动连接或修改生产数据库。

### 5. 回归

影响面较大的正式升级至少执行：

```powershell
go test ./...
go vet ./...
npm run build
npm run lint
git diff --check
```

后两条 npm 命令在 `webui` 目录运行。还要执行 SQLite 新库和旧库迁移验证，并记录
所有警告与未执行项。

### 6. 合并与基线

经确认后合并回 `master`，创建 Annotated `vendor-X.Y.Z`。随后更新：

- `.github/custom-upstream-baseline.env`；
- `.github/custom-upstream-delta.tsv`；
- `.github/upstream-shadowed-sources.tsv`；
- `.github/upgrades/X.Y.Z.md`。

默认不推送。推送 `master`、升级分支或 Tag 均需要单独确认。

## Release Workflow 注意事项

本仓库的 `.github/workflows/release.yml` 来自官方，历史上用于 `v*` Tag 构建 Release 和
GHCR。GitHub Glob 中 `v*` 同样匹配 `vendor-*`。当前候选树文件已改为仅手工触发并拒绝
`vendor-*`，它不是服务器部署入口；该限制只保护包含此文件的新提交和未来 Tag。

现有 `vendor-1.2.0` 指向的历史提交仍包含旧 `v*` 自动发布 Workflow，因此基线中的
`CUSTOM_VENDOR_TAG_PUSH_POLICY=local-only` 是硬约束。不得直接推送该 Tag；如果未来确有
远程保存需求，必须先单独确认并在 GitHub 侧临时停用 Release Workflow，推送后复核未
产生 Release/GHCR，再按原状态恢复。以后同步官方 Workflow 时也必须保留手工触发限制。

## 升级记录模板

```markdown
# Official upgrade vX.Y.Z

- Official tag and commit:
- Previous vendor baseline:
- Upgrade branch:
- Merge commits:
- Official/custom overlap:
- Shadow source review:
- Database review:
- Validation commands and results:
- Warnings and unexecuted checks:
- Deployment risks and rollback:
- Final vendor tag:
- Remote push status:
```

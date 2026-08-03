# Resin 手工服务器部署规范

## 当前模式

截至 2026-08-04，`o87110/Resin` 的 GitHub `Release` Workflow 处于启用状态，但远程
运行记录和 GitHub Release 均为 0。仓库中也没有自动连接生产服务器的部署 Workflow。
因此当前事实是：生产由维护者在服务器上手工部署，而不是通过 GitHub Release/GHCR
自动发布或自动部署。

当前候选树中的 `.github/workflows/release.yml` 已限制为仅手工触发，并显式拒绝
`vendor-*`。远程 `origin/master` 在这些变更提交和推送前仍是旧配置，而且现有
`vendor-1.2.0` 的 Tag Tree 也仍包含旧 `v*` 自动发布触发器，因此该 Tag 必须保持本地。
除非未来明确改用 Release 资产或 GHCR 部署，否则不引入 checksum、Manifest、镜像
Digest、自动 Tag 和自动发布等重型门禁。

## 必须保留的最小门禁

手工部署不等于无门禁。以下检查直接保护生产数据和二改功能：

1. 部署对象必须绑定准确 Commit SHA，优先使用已审核的 `vendor-*` 基线。
2. 保存本次实际执行的测试、构建、警告和未执行项。
3. 启动前备份 SQLite 数据库、当前程序或镜像、配置文件和启动参数。
4. 人工审核 Migration、请求日志补列和旧库兼容性。
5. 核对破坏性配置变化、端口映射和认证版本。
6. 启动后验证健康状态、数据库版本和关键代理链路。
7. 保留明确回退对象；失败时停止继续升级其他实例。

## 部署前检查

在本地或可信构建环境执行：

```powershell
git status --short --branch
git rev-parse HEAD
git describe --tags --always
go test ./...
go vet ./...
```

在 `webui` 目录执行：

```powershell
npm ci
npm run build
npm run lint
```

还应执行：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/verify-custom-upstream.ps1
git diff --check
```

如果服务器采用源码构建、二进制替换或容器重建，继续沿用现有方式；不要在没有明确
运维事实时擅自切换成官方 `ghcr.io/resinat/resin:latest`，该镜像不包含本仓库二改。

## 数据库与配置

正常启动会运行 SQLite Migration。升级前至少确认：

- 数据库备份可读且具备恢复路径；
- `schema_migrations` 不处于 dirty 状态；
- Migration 版本与候选代码预期一致；
- `request_logs` 旧表可补齐新增列；
- 自定义端点端口已在容器或主机网络中开放；
- `RESIN_AUTH_VERSION` 已删除或设置为 `V1`，不再使用 `LEGACY_V0`。

只读核对示例：

```sql
SELECT version, dirty FROM schema_migrations;
SELECT name, sql FROM sqlite_master
WHERE type = 'table' AND name = 'endpoints';
PRAGMA table_info(endpoints);
PRAGMA table_info(platforms);
PRAGMA table_info(request_logs);
```

不要在未备份和未确认时执行手工 `ALTER`、`INSERT`、`UPDATE`、`DELETE` 或生产迁移。

## 部署后验证

- 服务进程或容器稳定运行，没有 Migration 错误；
- 管理端可登录，平台和端点数据可读取；
- HTTP 正向代理、CONNECT、SOCKS4/5 至少各验证受影响路径；
- per-platform proxy token、优先级层级和排除规则生效；
- 故障转移能生成连接尝试和请求日志诊断字段；
- 数据库版本符合升级记录，`dirty = 0`；
- 未观察到端口冲突、认证格式错误或旧客户端集中失败。

## 回退

代码回退和数据库回退不是同一件事。若新版本已经执行前向 Migration，不应只替换旧
二进制就假定安全。优先停止服务、保存现场，并根据升级记录判断使用数据库备份恢复，
还是验证旧程序能兼容新 Schema。任何生产数据库恢复都需要单独确认。

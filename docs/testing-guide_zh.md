# Saola CLI 测试指南

[English](testing-guide.md) | **中文**

本指南涵盖 saola-cli 的单元测试、构建、端到端（E2E）测试和 CI 检查。

## 1. 单元测试

```bash
# 运行 Go 测试和 E2E 清理回归
make test

# 运行指定包的测试（带详细输出）
go test ./internal/packager/... -v
go test ./internal/tarutil/... -v -run TestReadTarInfo
go test ./internal/printer/... -v
go test ./internal/lang/... -v
```

### 各包的测试范围

| 包 | 有测试 | 说明 |
|---|--------|------|
| `internal/packager` | 是 | TAR/zstd 打包逻辑 |
| `internal/tarutil` | 是 | TAR 读写辅助函数 |
| `internal/printer` | 是 | 输出格式化（table/yaml/json） |
| `internal/lang` | 是 | 中英双语消息查找 |
| `internal/config` | 是 | 配置管理 |
| `internal/cmdutil` | 是 | 命令工具函数 |
| `internal/k8s` | 是 | Kubernetes 辅助函数 |
| `internal/version` | 是 | 版本信息 |
| `internal/waiter` | 是 | 异步等待逻辑 |
| `internal/cmd/pkgcmd` | 是 | 包管理命令 |
| `internal/cmd/operator` | 是 | Operator 命令 |
| `internal/cmd/middleware` | 是 | Middleware 命令 |
| `internal/cmd/create` | 是 | 资源创建 |
| `internal/cmd/baseline` | 是 | Baseline 查询 |
| `internal/cmd/action` | 是 | Action 命令 |
| `internal/client` | 是 | Kubernetes client 封装 |
| `internal/app` | 是 | 根命令注册 |
| `internal/consts` | 是 | 常量定义 |
| `internal/packages` | 是 | 包定义 |
| `internal/cmd/build` | 是 | 构建命令 |
| `internal/cmd/delete` | 是 | 删除命令 |
| `internal/cmd/describe` | 是 | 详情命令 |
| `internal/cmd/get` | 是 | 列表命令 |
| `internal/cmd/inspect` | 是 | 检查命令 |
| `internal/cmd/install` | 是 | 安装命令 |
| `internal/cmd/uninstall` | 是 | 卸载命令 |
| `internal/cmd/upgrade` | 是 | 升级命令 |
| `internal/cmd/resource` | 是 | 资源命令 |
| `internal/cmd/run` | 是 | 运行命令 |
| `internal/cmd/version` | 是 | 版本命令 |
| `internal/cmd/disable` | 是 | 禁用包 |
| `internal/cmd/images` | 是 | 镜像命令 |
| `internal/images` | 是 | 镜像发现与导出 |
| `internal/packagevalidator` | 是 | 本地包校验 |
| `internal/cmd/validate` | 否 | 命令封装，校验逻辑在 internal/cmd/pkgcmd 中测试 |
| `cmd/saola` | 是 | 命令退出码、升级等待及表格输出 |

## 2. 构建

```bash
# 构建二进制文件
make build

# 验证构建结果
./bin/saola version
```

构建结果中包含以下版本信息。

```
Version: <git-describe>
Git Commit: <commit-hash>
Build Date: <timestamp>
```

## 3. 在独立集群中运行 E2E

`make test` 使用回环地址上的模拟 Kubernetes API 和临时命令替身，可离线检查 CLI 退出码、升级等待、`UPGRADE` 列、Action 自动命名后的等待和脚本清理行为。以下命令可以单独运行这些检查。

```bash
go test ./cmd/saola -count=1 -v
go test ./internal/cmd/action -run '^TestActionRunWait$' -count=1 -v
bash hack/e2e-cleanup_test.sh
```

`make test-e2e` 会修改当前集群。请使用可丢弃的独立集群，核对 `kubectl` 的上下文，并确保 CLI 使用同一份 kubeconfig。准备好 Bash、kubectl、jq、已部署的 OpenSaola 和可供节点拉取的镜像。默认 ClickHouse 双分片双副本示例需要 `standard` 存储类和可访问的 ZooKeeper 服务 `zookeeper.zoo1ns`。

```bash
kubectl config current-context
kubectl get storageclass standard
kubectl -n zoo1ns get service zookeeper
PKG_DIR=../dataservice-baseline/clickhouse make test-e2e
```

| 环境变量 | 默认行为 |
|---|---|
| `PKG_DIR` | 必填，指向与示例匹配的包目录 |
| `SAOLA` | 构建并使用 `./bin/saola`，也可指定其他已编译的 CLI 路径 |
| `OPENSAOLA_DIR` | 留空沿用现有控制器。指定源码目录后才会构建镜像、安装 CRD 并部署控制器 |
| `OPERATOR_IMG` | 构建控制器时使用 `opensaola:latest`，需确保节点可以获取该镜像 |
| `PKG_NS` / `NS` | 包放在 `middleware-operator`，实例放在 `e2e-test` |
| `PKG_NAME` | 生成 `saola-e2e-<时间戳>-<进程号>`。若同名 Secret 已存在，脚本拒绝安装 |
| `SAMPLES` | 从 `./docs/e2e-samples` 读取两个 ClickHouse 示例。指定空目录可只测包和命令输出 |
| `EXPECTED_CH_PODS` | 默认至少 4 个 ClickHouse Pod |

### 如何判断通过

1. 确认本次安装的包已启用，检查包内容及基线。脚本在内存中替换示例的命名空间和包标签，使用 `create` 创建 MO、MID。同名实例已存在时创建会失败。
2. 检查 MO 的 Deployment 发布完成、MID 可用、ClickHouseInstallation 状态为 `Completed`，并在同一会话中用临时表验证 SQL 写入和读取。
3. 对本次创建的 MO、MID 分别执行 `upgrade --to-version <当前包版本> --wait 5m`。检查实例 UID、包名、版本、当前 generation 的 `Updating=True` 和 `reason=UpdatingSuccess`，确认升级标记已清除。单包测试覆盖同版本重新发布。跨版本验证需要另备源包与目标包。
4. 核对输出格式和预期失败的命令。退出时脚本依次核对 MID、MO、包 Secret 的 UID，只清理本次创建且身份匹配的对象。删除 MID 后须等待同名 ClickHouseInstallation 消失，再删除 MO，最后用 `saola uninstall --wait 5m` 卸载包。UID 改变、等待超时或清理失败时停止后续清理，保留原始错误并返回非零退出码。

只有最后出现 `saola-cli E2E TEST PASSED` 且退出码为 0 才算通过。检查日志中的 `SKIP`，缺少示例时对应的实例步骤会跳过。命名空间、CRD、控制器和外部依赖会保留。安装中断且尚未记录 UID 时，按日志中的包名核对可能遗留的资源，避免手动删除其他测试的包。

## 4. CI 检查

```bash
make lint
make test
bash hack/release-metadata_test.sh
go test -race ./... -count=1
golangci-lint run
make build
```

CI 在无集群环境下执行清理回归和 Go 竞态检测。真实集群的 `make test-e2e` 需要单独运行。

## 5. 故障排查

| 现象 | 原因 | 解决方法 |
|------|------|---------|
| `make build` 报缺少模块 | 依赖未拉取 | 先运行 `make tidy` |
| `saola get package` 返回空 | 包未安装或命名空间不对 | 检查 `--pkg-namespace` 参数 |
| Operator 卡在 `Pending` | CRD 未安装 | 运行 `kubectl apply -f $PKG_DIR/crds/` |
| Middleware 卡在 `Pending` | Operator 未就绪 | 检查 MO 的 `Available` 状态和对应 Deployment 的发布进度 |
| `Cleanup incomplete` | UID 改变、实例仍在删除或包仍被引用 | 核对脚本中的命名空间、实例、Operator 日志和包名，保留正在处理删除的 Operator |
| `connection refused` 错误 | kubeconfig 未配置 | 检查 `KUBECONFIG` 环境变量或 `--kubeconfig` 参数 |

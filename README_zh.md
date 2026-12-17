# Saola CLI

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev/)

[English](README.md) | **中文**

[OpenSaola](https://github.com/harmonycloud/opensaola) 的命令行管理工具 — 管理 Kubernetes 上的中间件生命周期：包安装、实例创建、状态查询、版本升级与资源清理。

## 特性

- **kubectl 风格** — `get`/`create`/`delete`/`describe` 等动词 + 资源类型，学习成本低
- **交互式创建** — TUI 表单引导选择 Baseline、填写参数，无需手写 YAML
- **中英双语** — `--lang zh|en` 切换所有命令帮助和输出信息
- **包管理** — 打包、安装、升级、卸载中间件包（zstd 压缩 TAR 格式）
- **镜像交付** — 发现包依赖镜像，导出 OCI/Docker 归档并导入离线仓库
- **实例升级** — 用 `UPGRADE` 查看发布进度和结果，用 `--wait` 等待指定包版本和基线。
- **多格式输出** — `table`/`yaml`/`json`/`wide`/`name`，便于脚本集成

## 支持的中间件

Saola 通过 OpenSaola Operator 包管理以下中间件：

| 中间件 | 说明 | 仓库 |
|--------|------|------|
| MySQL | 关系型数据库，支持主从和代理模式 | [harmonycloud/mysql](https://github.com/harmonycloud/mysql) |
| PostgreSQL | 高级关系型数据库，支持高可用 | [harmonycloud/postgresql](https://github.com/harmonycloud/postgresql) |
| Apache Kafka | 分布式事件流平台 | [harmonycloud/kafka](https://github.com/harmonycloud/kafka) |
| Redis | 内存数据存储，支持哨兵和集群模式 | [harmonycloud/redis](https://github.com/harmonycloud/redis) |
| Elasticsearch | 分布式搜索和分析引擎 | [harmonycloud/elasticsearch](https://github.com/harmonycloud/elasticsearch) |
| Apache ZooKeeper | 分布式协调服务 | [harmonycloud/zookeeper](https://github.com/harmonycloud/zookeeper) |
| RabbitMQ | AMQP 消息代理 | [harmonycloud/rabbitmq](https://github.com/harmonycloud/rabbitmq) |

## 安装

> 本文适用于 [Saola CLI v1.3.0](https://github.com/harmonycloud/saola-cli/releases/tag/v1.3.0)。在脚本中使用 `upgrade --wait` 前，请用 `saola version` 核对版本。v1.1.0 没有 `UPGRADE` 列，目标包安装被拒时仍可能返回成功。

### 从源码构建

```bash
git clone --branch v1.3.0 https://github.com/harmonycloud/saola-cli.git
cd saola-cli
make build
```

构建产物在 `bin/saola`，拷贝到 `$PATH` 即可使用：

```bash
cp bin/saola /usr/local/bin/
```

### go install

```bash
go install github.com/harmonycloud/saola-cli/cmd/saola@v1.3.0
```

## 快速上手

```bash
# 1. 安装中间件包
saola install ./redis-pkg --pkg-namespace middleware-operator --wait 5m

# 2. 在 my-ns 中交互式创建实例。需要 Operator 时，先创建 MO，待其就绪后再创建 MID。
saola create -n my-ns

# 3. 查看实例状态
saola get middleware -n my-ns
saola get operator -n my-ns

# 4. 查看实例详情
saola describe middleware my-redis -n my-ns
```

### 怎么判断升级成功

对已经提交的升级，先看 `UPGRADE`。`VERSION` 是当前选中的包版本，`STATE` 是当前协调状态。

```bash
saola get middleware my-redis -n my-ns
saola get operator my-redis-op -n my-ns
```

`InProgress` 表示处理中，`Retrying` 表示发布失败后仍在重试，`Succeeded` 表示目标资源已发布，`Failed` 表示最近一次升级失败，`-` 表示没有记录。**旧版本可用时也可能显示 `Available / Failed`。** 用 `-o yaml` 查看 `status.conditions` 中 `Updating` 的 `message`，核对目标版本与原因。发布成功后仍要检查工作负载和业务数据。

[实例升级步骤、等待与故障处理](docs/saola-cli-usage.md#如何判断实例升级结果)

### 使用例子：导出镜像到离线仓库

假设本地包目录为 `./redis-pkg`，源仓库为 `registry.example.com/middleware`，目标离线仓库为 `registry.internal.example.com/middleware`。将这些路径和地址替换为实际值。导出与导入机器都需要安装 `skopeo`。

在源环境执行：

```bash
# 检查包并登录源仓库
saola validate ./redis-pkg
skopeo login registry.example.com

# 预览镜像候选；此步骤不下载或验证镜像是否存在
saola images export ./redis-pkg -r registry.example.com/middleware --dry-run

# 导出镜像，默认保留多架构清单
saola images export ./redis-pkg \
  -r registry.example.com/middleware \
  -o redis-images.tar
```

把生成的 **`redis-images.tar` 和 `redis-images.tar.lock.json` 两个文件一起**复制到目标环境，然后执行：

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

导入完成后，镜像位于目标仓库；部署时还需将包使用的镜像仓库配置指向该地址。更多交付步骤见[离线交付完整例子](docs/saola-cli-usage.md#65-中间件包与镜像离线交付)。

### 使用例子：导出后加载到本机 Docker

单架构机器使用 `docker` 格式，导出端需要 Docker 或 nerdctl；以下以 Docker 为例：

```bash
docker login registry.example.com
saola images export ./redis-pkg \
  -r registry.example.com/middleware \
  --format docker --platform linux/amd64 \
  -o redis-amd64.tar

# 将归档复制到目标机器后执行
docker load -i redis-amd64.tar
```

ARM64 机器将平台改为 `linux/arm64`。同时交付 AMD64 和 ARM64 时使用 `--format docker-multi --platforms linux/amd64,linux/arm64`：导出端需要 skopeo，加载端 Docker 必须启用 containerd image store。三种格式的区别见[镜像导出与导入](docs/saola-cli-usage.md#37-中间件包镜像导出与导入)。

## 命令参考

### 顶级命令

| 命令 | 说明 |
|------|------|
| `create` | 从 YAML 文件或交互式 TUI 创建 Middleware / MiddlewareOperator |
| `get` | 列出或查看资源 |
| `describe` | 显示资源详细信息（Spec、Status、Conditions） |
| `delete` | 删除资源 |
| `run` | 触发 MiddlewareAction（一次性运维操作） |
| `upgrade` | 升级包或 Middleware / MiddlewareOperator 实例 |
| `install` | 安装中间件包到集群 |
| `uninstall` | 卸载中间件包 |
| `build` | 打包本地目录为 zstd 压缩 TAR（不安装） |
| `inspect` | 查看已安装包的内容和元数据 |
| `images export <dir>` | 导出中间件包依赖镜像，支持单架构与多架构归档 |
| `images import <archive>` | 将 OCI 镜像归档推送到目标仓库 |
| `validate <dir>` | 本地校验包结构及模板，无需连接集群 |
| `disable package <name>` | 禁用包，保留 Secret 和已发布资源 |
| `package` (`pkg`) | 包操作：build、validate、install、disable、uninstall、upgrade、list、inspect |
| `completion` | 生成 Bash、Zsh、Fish 或 PowerShell 补全脚本 |
| `help` | 查看命令帮助 |
| `version` | 显示版本信息 |

### 资源子命令

以 `get` 为例，其他动词（`describe`/`delete`/`upgrade`）结构类似：

| 子命令 | 别名 | 说明 |
|--------|------|------|
| `get middleware [name]` | `mw`, `mid` | 列出或查看 Middleware |
| `get operator [name]` | `op` | 列出或查看 MiddlewareOperator |
| `get action [name]` | `act` | 列出或查看 MiddlewareAction |
| `get baseline [name]` | `bl` | 查看已安装包中的 Baseline |
| `get package [name]` | `pkg` | 列出或查看已安装包 |
| `get all` | - | 聚合输出 middleware + operator + action |

### upgrade 子命令

先发布目标包。`--to-version` 使用目标包 `metadata.yaml` 的 `version`，不填应用版本。以下示例假设目标包版本为 `2.0.0`，并已确认现有实例支持原地升级。

```bash
saola upgrade ./redis-pkg-v2 --wait 5m
saola get package
```

有 Operator 时，先升级 `spec.baseline` 与 MID 的 `spec.operatorBaseline.name` 匹配的 MO。直接 GVK 模式跳过此步。

```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
```

确认主 Deployment 就绪、旧 MID 仍能读回原数据后，再升级原 MID。

```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0 --wait 5m
```

同名同内容的包可用 `upgrade <目录>` 重试。内容变化时递增包版本并使用新 Secret 名。未带 `--wait` 的实例升级只确认提交或复用请求。

### run 命令

```bash
# 触发 Action（如备份、恢复）
saola run <baseline> --middleware <mw-name> --params key1=val1,key2=val2 -n my-ns
```

## 全局 Flags

| Flag | 简写 | 默认值 | 说明 |
|------|------|--------|------|
| `--kubeconfig` | - | `$KUBECONFIG` 或 `~/.kube/config` | kubeconfig 文件路径 |
| `--context` | - | - | kubeconfig context |
| `--namespace` | `-n` | - | 目标命名空间 |
| `--pkg-namespace` | - | `middleware-operator` | 包 Secret 所在命名空间 |
| `--lang` | - | `zh` | 语言：`zh`（中文）/ `en`（英文） |
| `--log-level` | - | `info` | 日志级别：debug/info/warn/error |
| `--no-color` | - | `false` | 禁用彩色输出 |

常用资源命令还支持：

| Flag | 简写 | 说明 |
|------|------|------|
| `--all-namespaces` | `-A` | 列出所有命名空间的资源 |
| `--output` | `-o` | 输出格式：`table`/`yaml`/`json`/`wide`/`name` |
| `--wait` | - | 等待操作完成的超时时间（如 `5m`） |
| `--dry-run` | - | 预览变更，不实际执行 |

## 配置

### 环境变量

| 变量 | 说明 |
|------|------|
| `KUBECONFIG` | kubeconfig 文件路径 |
| `SAOLA_NAMESPACE` | 默认命名空间 |
| `SAOLA_PKG_NAMESPACE` | 包 Secret 命名空间（默认 `middleware-operator`） |

### 优先级

`-n` 优先于文件中的 `metadata.namespace` 和 `SAOLA_NAMESPACE`。MID、Action 和列表查询还可回退到当前 context 的命名空间，再回退到 `default`。按名称操作 MO 时显式传 `-n` 或设置 `SAOLA_NAMESPACE`。`--pkg-namespace` 单独指定包 Secret 所在的命名空间。

## 项目结构

```
saola-cli/
├── cmd/saola/          # 入口
├── internal/
│   ├── app/            # 根命令注册
│   ├── cmd/            # 所有子命令实现
│   │   ├── action/     # MiddlewareAction
│   │   ├── baseline/   # Baseline 查询
│   │   ├── build/      # 包构建
│   │   ├── create/     # 资源创建（含交互式 TUI）
│   │   ├── delete/     # 资源删除
│   │   ├── describe/   # 资源详情
│   │   ├── get/        # 资源列表
│   │   ├── inspect/    # 包检查
│   │   ├── install/    # 包安装
│   │   ├── middleware/  # Middleware 资源组
│   │   ├── operator/   # MiddlewareOperator 资源组
│   │   ├── pkgcmd/     # 包管理命令
│   │   ├── upgrade/    # 升级
│   │   ├── uninstall/  # 卸载
│   │   ├── run/        # Action 执行
│   │   └── version/    # 版本信息
│   ├── client/         # Kubernetes client 封装
│   ├── config/         # 配置管理
│   ├── consts/         # 项目常量
│   ├── lang/           # 中英双语支持
│   ├── packager/       # TAR/zstd 打包解包
│   ├── printer/        # 输出格式化（table/yaml/json）
│   ├── version/        # 版本信息注入
│   └── waiter/         # 异步等待逻辑
├── Makefile
└── go.mod
```

## 构建与测试

```bash
# 构建
make build          # 编译到 bin/saola

# 测试
make test           # Go 测试和无需集群的 E2E 脚本回归
make lint           # go vet 静态检查

# 其他
make tidy           # 整理 go modules
make clean          # 清理构建产物
```

版本信息通过 ldflags 注入：

```bash
saola version
# Version: <git-describe>
# Git Commit: <commit-sha>
# Build Date: <UTC-timestamp>
```

### 自动发布

发布工作流由 Saola CLI 独立完成：

- 推送到 `main` 时，仅以 `dev-<12 位 sha>` 版本生成工作流产物，不创建 GitHub Release。
- 推送 `vMAJOR.MINOR.PATCH` tag（可带 SemVer 预发布后缀）时，发布不可变的 GitHub Release，其中包含两个 Linux 二进制、`SHA256SUMS`、SBOM、签名和 attestations。
- OpenSaola 从自身 Docker 工作流解析已发布的最终 Release。
- 不需要 `OPENSAOLA_DISPATCH_TOKEN`，也不发送 `repository_dispatch` 事件。

每次发布包含静态的 `linux/amd64`、`linux/arm64` 二进制、`SHA256SUMS`、SPDX JSON SBOM 和无密钥 Sigstore bundle。GitHub provenance attestation 通过 GitHub artifact attestation 服务与这些文件关联，不是 `dist/` 中的文件，也不是 GitHub Release asset。stable Release asset 不可变：已有资产必须逐字节一致，已发布 Release 不允许原地修补，draft 只有在每项上传资产均被重新下载并验证后才会发布。版本、完整 commit SHA 与 UTC 构建时间均从触发提交确定。可在本地复现发布产物：

```bash
make release-build
make release-checksums
```

## 管理的 CRD 类型

Saola 通过 [OpenSaola](https://github.com/harmonycloud/opensaola) Operator 管理以下 Kubernetes 自定义资源：

| CRD | 缩写 | 说明 |
|-----|------|------|
| Middleware | `mid` | 中间件实例 |
| MiddlewareOperator | `mo` | 管理某类中间件的 Operator 实例 |
| MiddlewareAction | `ma` | 一次性运维操作（备份、恢复等） |
| MiddlewareBaseline | `mb` | Middleware 基线配置模板 |
| MiddlewareOperatorBaseline | `mob` | Operator 基线配置模板 |
| MiddlewarePackage | `mp` | 中间件分发包 |

## 文档

- [使用文档](docs/saola-cli-usage.md) | [Usage Guide (English)](docs/saola-cli-usage_en.md)
- [中间件包镜像导出与导入](docs/saola-cli-usage.md#37-中间件包镜像导出与导入)
- [测试指南](docs/testing-guide_zh.md) | [Testing Guide (English)](docs/testing-guide.md)
- [OpenSaola 技术文档](https://github.com/harmonycloud/opensaola/blob/master/docs/opensaola-technical.md)
- [包适配指南](https://github.com/harmonycloud/opensaola/blob/master/docs/opensaola-packaging.md)
- [故障排查指南](https://github.com/harmonycloud/opensaola/blob/master/docs/troubleshooting_zh.md)

## 参与贡献

欢迎贡献！请参阅 [CONTRIBUTING.md](CONTRIBUTING.md) 了解贡献指南。

## 许可证

Copyright 2025 The OpenSaola Authors.

基于 Apache License 2.0 许可证开源。详见 [LICENSE](LICENSE)。

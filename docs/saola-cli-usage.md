# Saola CLI 使用文档

**中文** | [English](saola-cli-usage_en.md)

> 本指南适用于 Saola CLI v1.3.0。先用 `saola version` 核对构建。自动化依赖退出码时，请先阅读[如何判断实例升级结果](#如何判断实例升级结果)。

## 目录

- [1. 概览](#1-概览)
  - [1.1 saola-cli 是什么](#11-saola-cli-是什么)
  - [1.2 核心功能](#12-核心功能)
  - [1.3 与 OpenSaola / dataservice-baseline 的关系](#13-与-opensaola--dataservice-baseline-的关系)
  - [1.4 安装与构建](#14-安装与构建)
- [2. 全局配置](#2-全局配置)
  - [2.1 Kubeconfig 配置](#21-kubeconfig-配置)
  - [2.2 命名空间选项](#22-命名空间选项)
  - [2.3 输出格式（-o flag）](#23-输出格式-o-flag)
  - [2.4 其他全局 Flag](#24-其他全局-flag)
  - [2.5 环境变量](#25-环境变量)
- [3. 命令参考](#3-命令参考)
  - [3.1 包管理（saola pkg）](#31-包管理saola-pkg)
  - [3.2 中间件实例管理](#32-中间件实例管理)
    - [如何判断实例升级结果](#如何判断实例升级结果)
  - [3.3 Operator 管理](#33-operator-管理)
  - [3.4 Baseline 管理](#34-baseline-管理)
  - [3.5 Action 管理](#35-action-管理)
  - [3.6 顶层命令](#36-顶层命令)
  - [3.7 中间件包镜像导出与导入](#37-中间件包镜像导出与导入)
  - [3.8 本地包校验](#38-本地包校验)
  - [3.9 命令帮助与 Shell 补全](#39-命令帮助与-shell-补全)
- [4. 包（Package）规范](#4-包package规范)
  - [4.1 TAR 包格式和目录结构](#41-tar-包格式和目录结构)
  - [4.2 metadata.yaml 要求](#42-metadatayaml-要求)
  - [4.3 包状态机](#43-包状态机)
- [5. Secret 结构](#5-secret-结构)
  - [5.1 包安装后生成的 Secret](#51-包安装后生成的-secret)
  - [5.2 Secret Labels 和 Annotations](#52-secret-labels-和-annotations)
  - [5.3 Secret data 字段](#53-secret-data-字段)
- [6. 完整工作流示例](#6-完整工作流示例)
  - [6.1 从零开始的完整流程](#61-从零开始的完整流程)
  - [6.2 包生命周期](#62-包生命周期)
  - [6.3 先升级 MO 再升级 MID](#63-先升级-mo-再升级-mid)
  - [6.4 清理测试实例](#64-清理测试实例)
  - [6.5 中间件包与镜像离线交付](#65-中间件包与镜像离线交付)
- [7. 交互式创建详解](#7-交互式创建详解)
  - [7.1 交互流程](#71-交互流程)
  - [7.2 JSON Schema 支持](#72-json-schema-支持)
  - [7.3 参数验证](#73-参数验证)
- [8. 输出格式](#8-输出格式)
  - [8.1 Table 格式](#81-table-格式)
  - [8.2 JSON 格式](#82-json-格式)
  - [8.3 YAML 格式](#83-yaml-格式)
  - [8.4 Name 格式](#84-name-格式)
- [9. 配置与环境](#9-配置与环境)
  - [9.1 配置文件](#91-配置文件)
  - [9.2 环境变量](#92-环境变量)
- [10. 与其他项目的数据流](#10-与其他项目的数据流)
  - [10.1 saola-cli --> dataservice-baseline（消费包）](#101-saola-cli----dataservice-baseline消费包)
  - [10.2 saola-cli --> OpenSaola（创建 K8s 资源）](#102-saola-cli----opensaola创建-k8s-资源)
  - [10.3 完整数据流图](#103-完整数据流图)

---

## 1. 概览

### 1.1 saola-cli 是什么

saola-cli 是 OpenSaola 的命令行伴侣工具（CLI companion），用于管理 Kubernetes 集群中的中间件包（Package）、Middleware 和 MiddlewareOperator 自定义资源、触发 Action 运维操作，以及查询 Baseline 模板。

项目名称：`saola-cli`，编译产物二进制名称：`saola`。

### 1.2 核心功能

- **包管理（Package）**：将本地目录打包为 zstd 压缩 TAR 归档，安装/卸载/升级/列出/检查已安装的中间件包。
- **Middleware 实例管理**：创建、查询、描述、升级、删除 Middleware 自定义资源。
- **MiddlewareOperator 管理**：创建、查询、描述、升级、删除 MiddlewareOperator 自定义资源。
- **Baseline 查询**：列出和查看已安装包中嵌入的 MiddlewareBaseline / MiddlewareOperatorBaseline / MiddlewareActionBaseline。
- **Action 管理**：触发一次性运维操作（MiddlewareAction），查询和描述其执行状态。
- **交互式创建**：通过终端引导式表单（基于 charmbracelet/huh）选择 baseline、填写参数、预览 YAML 并确认创建。
- **多语言支持**：通过 `--lang` 切换中文（默认）/ 英文界面。
- **kubectl 风格快捷命令**：`saola get`、`saola create`、`saola delete`、`saola describe`、`saola run` 等。
- **包禁用与卸载分离**：`saola disable package <name>` 仅禁用包；`saola uninstall <name>` 会清理包资源并删除包 Secret。

### 1.3 与 OpenSaola / dataservice-baseline 的关系

| 项目 | 职责 | 与 saola-cli 的关系 |
|------|------|---------------------|
| **OpenSaola** | Kubernetes Operator，监听 CRD 变化并 reconcile 中间件生命周期 | saola-cli 创建的 Secret / CR 由 OpenSaola 消费和处理 |
| **dataservice-baseline** | 提供 40+ 中间件的 CUE/Go 模板、Baseline 定义、Action 模板 | saola-cli 打包的目录内容来源于 dataservice-baseline 构建产物 |

`saola build` 生成本地归档。`saola install` 或 `saola upgrade <目录>` 将包发布到集群。`saola create` 创建实例，后续由 OpenSaola 根据包定义协调资源。

### 1.4 安装与构建

```bash
# 从源码构建
cd saola-cli
make build

# 二进制产物位于 bin/saola
./bin/saola version
```

构建时通过 `-ldflags` 注入版本信息：

| 变量 | 说明 |
|------|------|
| `Version` | 正式发布使用精确标签；本地 Makefile 构建使用 git describe，无法获取时回退到 `dev` |
| `GitCommit` | 完整 Git commit hash，无法获取时回退到 `unknown` |
| `BuildDate` | 来源提交时间转换为 UTC，无法获取时回退到 `unknown` |

---

## 2. 全局配置

### 2.1 Kubeconfig 配置

saola 使用标准的 kubeconfig 加载规则：

1. `--kubeconfig` flag 显式指定路径
2. `$KUBECONFIG` 环境变量，可按操作系统的路径列表分隔符指定多份文件
3. `~/.kube/config` 默认路径

可通过 `--context` 指定使用的 kubeconfig context。

### 2.2 命名空间选项

| 操作 | 命名空间选择顺序 |
|---|---|
| MID、Action、MO 列表、`get all` | `-n` → `SAOLA_NAMESPACE` → 所选 context 的命名空间 → `default`。支持 `-A` 的列表命令可跨命名空间查询。 |
| 按名称查询、描述、升级或删除 MO | `-n` → `SAOLA_NAMESPACE`。两者都未指定时会报错。 |
| `create -f` | `-n` → 清单的 `metadata.namespace` → `SAOLA_NAMESPACE`。MID 还可回退到 context 和 `default`，MO 需要明确的命名空间。 |
| 包 Secret | `--pkg-namespace` → `SAOLA_PKG_NAMESPACE` → `middleware-operator`。应与 OpenSaola 的数据命名空间一致。 |

例如，实例在 `my-ns`、包在 `packages` 时，执行 `saola create -f middleware.yaml -n my-ns --pkg-namespace packages`。

### 2.3 输出格式（-o flag）

以下是常见的 `-o` / `--output` 格式。用具体子命令的 `--help` 查看可选项。

| 格式 | 说明 |
|------|------|
| `table` | 默认，对齐的表格输出 |
| `wide` | 展开表格，例如 MID 和 MO 额外显示 LABELS |
| `yaml` | 完整 YAML 格式输出 |
| `json` | 缩进 JSON 格式输出 |
| `name` | 仅输出 `type/name`，类似 `kubectl get -o name` |

### 2.4 其他全局 Flag

| Flag | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `--lang` | string | `zh` | 显示语言：`zh`（中文）或 `en`（英文） |
| `--log-level` | string | `info` | 日志级别：`debug`、`info`、`warn`、`error` |
| `--no-color` | bool | `false` | 禁用彩色输出 |
| `-h`, `--help` | bool | `false` | 显示帮助信息 |

### 2.5 环境变量

| 环境变量 | 对应 Flag | 说明 |
|----------|-----------|------|
| `KUBECONFIG` | `--kubeconfig` | kubeconfig 文件路径 |
| `SAOLA_NAMESPACE` | `--namespace` | 默认资源命名空间 |
| `SAOLA_PKG_NAMESPACE` | `--pkg-namespace` | 默认包 Secret 命名空间 |

> 注意：命令行 flag 优先于环境变量。环境变量仅在对应 flag 未显式设置时生效。

---

## 3. 命令参考

### 3.1 包管理（saola pkg）

包管理命令组通过 `saola package`（别名 `saola pkg`）访问，也可通过顶层快捷命令直接使用。

---

#### saola pkg build

**语法**: `saola package build <pkg-dir> [flags]`

**说明**: 将本地目录打包为 zstd 压缩的 TAR 文件，不执行安装。适用于 CI 流水线或离线分发场景。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<pkg-dir>` | - | 位置参数 | 必填 | 本地包目录路径 |
| `--output` | `-o` | string | `<name>-<version>.pkg` | 输出文件路径 |

**示例**:
```bash
# 打包当前目录
saola package build .

# 指定输出路径
saola package build ./my-redis --output ./dist/redis-v1.pkg
```

**注意事项**:
- 包目录必须包含 `metadata.yaml` 文件，且 `name` 和 `version` 为必填字段。
- 输出目录不存在时会自动创建。
- 隐藏文件和目录（以 `.` 开头）会被自动跳过。

---

#### saola pkg install

**语法**: `saola package install <pkg-dir> [flags]`

**说明**: 将本地包目录打包并在 `pkg-namespace` 中创建 Immutable Secret。OpenSaola 检测到 Secret 后会自动安装该包。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<pkg-dir>` | - | 位置参数 | 必填 | 本地包目录路径 |
| `--name` | - | string | `<name>-<version>` | 覆盖 Secret 名称 |
| `--wait` | - | duration | `0`（不等待） | 等待安装完成的超时时间（如 `5m`） |
| `--dry-run` | - | bool | `false` | 打包并打印目标 Secret 名称，不创建资源或输出完整 YAML |

**示例**:
```bash
# 从当前目录安装
saola package install .

# 指定名称并等待
saola package install ./my-redis --name redis-v1 --wait 5m

# 仅预览
saola package install . --dry-run
```

**注意事项**:
- 若同名 Secret 已存在，命令会报错并提示使用 `package upgrade`。
- 发布账号在 `--pkg-namespace` 指定的命名空间需要对 Secret 的 `get`、`list`、`create` 和 `patch` 权限。CLI 按组件和版本列出 Secret 元数据。发生并发冲突时，CLI 需要 `delete` 权限清理本次尚未启用的 Secret。
- 每个组件版本对应一个 Secret 名称。首次发布可用 `--name` 指定名称，后续操作沿用该名称。若发布中断，用原目录、原名称运行 `saola package upgrade <pkg-dir> --wait 5m`；首次使用过 `--name` 时，重试时也传入相同值。
- `--wait` 等待 `middleware.cn/enabled=true`，遇到安装错误时报告原因。包启用后，原有 MID 和 MO 仍需单独升级。
- 安装失败时，Secret 上的 `installError` annotation 会包含错误信息。

---

#### saola pkg disable

**语法**: `saola package disable <name>`

**说明**: 将包 Secret 标记为 `enabled=false`，不删除 Secret，也不清理已发布的 Baseline / Configuration / Action 等包资源。

**示例**:
```bash
saola package disable redis-v1
saola disable package redis-v1
```

**注意事项**:
- disable 是可逆的状态切换，不等价于卸载。
- 若包存在待处理的 install/uninstall 注解，命令会报错，需等待当前操作完成后再禁用。

---

#### saola pkg uninstall

**语法**: `saola package uninstall <name> [flags]`

**说明**: 请求真实卸载包。CLI 会先检查是否存在引用该包的 Middleware 或 MiddlewareOperator；若存在会报错并提示先删除对应实例。检查通过后，CLI 会给包 Secret 添加 `middleware.cn/package-secret-cleanup` finalizer 并发起删除；OpenSaola 在 Secret 处于 Terminating 状态时清理包发布的资源，最后移除 finalizer，让 Kubernetes 删除包 Secret。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | 包 Secret 名称 |
| `--wait` | - | duration | `0`（不等待） | 等待卸载完成的超时时间 |

**示例**:
```bash
saola package uninstall redis-v1
saola package uninstall redis-v1 --wait 5m
```

**注意事项**:
- 先确认没有 MID 或 MO 引用该包。升级时保留源归档，直到引用已迁移并确认无需依赖它回退。
- `--wait` 的完成条件是包 Secret 被删除（NotFound）。
- 若 OpenSaola 二次检查发现包仍被使用，会在 Secret 上写入 `middleware.cn/uninstallError` 并保留 finalizer；删除引用后，Operator 后续重试会继续清理。

---

#### saola pkg upgrade

**语法**: `saola package upgrade <pkg-dir> [flags]`

**说明**: 按包版本创建 Secret，由 Operator 切换当前启用的包。重复升级同名同内容的包会复用原 Secret；已禁用的包会重新请求启用。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<pkg-dir>` | - | 位置参数 | 必填 | 本地包目录路径 |
| `--name` | - | string | `<name>-<version>` | 覆盖 Secret 名称 |
| `--wait` | - | duration | `0`（不等待） | 升级后等待安装完成的超时时间 |

**示例**:
```bash
# 使用默认名称发布，或以相同内容接续等待
saola package upgrade ./my-redis --wait 5m

# 仅当该版本最初指定了 redis-custom 时，改用下面这条命令
saola package upgrade ./my-redis --name redis-custom --wait 5m
```

**注意事项**:
- 目标 Secret 不存在时会新建。若目标包已启用或正在安装，使用相同目录内容和包名可以继续等待。
- 安装和升级共用组件版本的名称约束、发布权限和中断恢复方式，详见上方安装章节。
- 同名 Secret 的包内容有变化时，命令报错并保留原包。请递增 `metadata.yaml` 的 `version` 并使用默认名称；自定义 `--name` 时为新版本选择新名称。
- 目标有 `middleware.cn/installError`、正在删除或身份不符时，CLI 会拒绝复用。已修正的包内容应使用新版本。**v1.1.0 的同名升级会删除并重建目标 Secret**，使用该版时先核实目标名称，避免覆盖现有归档。

---

#### saola pkg inspect

**语法**: `saola package inspect <name> [flags]`

**说明**: 从 `pkg-namespace` 中读取指定包的 Secret，解压 TAR 归档并展示包内文件列表及元数据。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | 包 Secret 名称 |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`yaml`、`json` |

**示例**:
```bash
saola package inspect redis-v1
saola package inspect redis-v1 -o yaml
```

**注意事项**:
- `table` 格式输出元数据字段和文件列表（含每个文件的大小）。
- `yaml` / `json` 格式输出完整的包数据结构。

---

#### saola pkg list

**语法**: `saola package list [flags]`（别名：`saola package ls`）

**说明**: 列出 `pkg-namespace` 中所有已安装的中间件包 Secret。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--component` | - | string | 空 | 按组件名过滤 |
| `--version` | - | string | 空 | 按包版本过滤 |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`yaml`、`json` |

**示例**:
```bash
saola package list
saola package list --component redis
saola package list -o yaml
```

**注意事项**:
- 表格输出列：`NAME`、`COMPONENT`、`VERSION`、`ENABLED`、`CREATED`。
- 包查询识别 `middleware.cn/project` 为 `opensaola` 或历史值 `zeus-operator` 的 Secret。按名称查询其他 Secret 会报错。
- 无包时输出 "No packages found."。

---

### 3.2 中间件实例管理

使用 `saola get middleware`、`saola describe middleware`、`saola upgrade middleware` 和 `saola delete middleware` 管理实例；资源类型可简写为 `mw` 或 `mid`。创建使用 `saola create -f <file>`。

#### 如何判断实例升级结果

先看 `UPGRADE`，再对照 `VERSION` 和 `BASELINE` 核实目标。`STATE` 反映当前协调状态。下面是同一实例的三次查询，省略了命名空间、基线和时间列。

```text
NAME       STATE         VERSION   UPGRADE
my-redis   Available     1.0.0     Failed
my-redis   Unavailable   2.0.0     Retrying
my-redis   Available     2.0.0     Succeeded
```

第一次尝试升级到 `1.1.0`，目标包安装被拒，旧版仍可用。之后改升 `2.0.0`，版本标签已变，资源写入暂时失败。故障解除后，原请求完成。

| `UPGRADE` | 判断依据 | 下一步 |
|---|---|---|
| `InProgress` | 有 `middleware.cn/update` 请求，或正在发布，或 `Updating=Unknown` | 等待处理。新请求优先于历史结果。 |
| `Conflict` | 控制器为当前代报告了现场配置冲突 | 先运行 `saola resolve` 查看。反复等待不会替你决定是否删除。 |
| `Resolving` | 已提交处理方式，仍在等待控制器核对 | 等待结果。若出现新的冲突，重新查看。 |
| `Retrying` | 已切包，`middleware.cn/pending-upgrade` 存在且当前代 `Updating=False` | 按 `message` 排障，保留发布记录。 |
| `Failed` | 没有待处理标记，最近的 `Updating=False` | 核对失败目标和原因，修复后再提交。 |
| `Succeeded` | 没有待处理标记，最近的 `Updating=True` | 验证目标基线、实际工作负载和原业务数据。 |
| `-` | 没有待处理标记，也没有 `Updating` 条件 | 旧控制器可能未保留结果。核对实际目标。 |

以下命令可读出失败的目标版本及原因。检查 MO 时把 `middleware my-redis` 换为 `operator my-redis-op`。

```bash
saola get middleware my-redis -n my-ns
saola get middleware my-redis -n my-ns -o json |
  jq -r '.status.conditions[]? | select(.type=="Updating") | [.status, .reason, .message] | @tsv'
```

**脚本怎样等待。** 不带 `--wait` 或使用 `--wait 0` 时，返回 0 只表示请求已提交或已复用。要等待目标发布，请传入时长，例如 `--wait 5m`。

- CLI 跟踪原对象 UID，等待 `middleware.cn/update` 和 `middleware.cn/pending-upgrade` 都清除。成功时实际包版本及基线符合目标，`status.observedGeneration` 等于 `metadata.generation`，`status.state` 为 `Available`。重建、删除、目标被拒或等待超时会返回非零退出码。
- 在途请求的版本和基线都相同时，可重复执行同一命令接续等待。超时只结束客户端等待。发布仍在重试时，CLI 会提示已观察到的失败原因。若原请求已结束，重新执行可能再次发起发布。
- 排队时指定不同目标会被拒绝。仅剩待发布记录时，指定不同目标会收到警告，CLI 随后会提交新请求。排查时用 `get` 查看状态，避免无意切换目标。

**版本兼容。** OpenSaola v1.6.0 可能缺少升级结果，Saola CLI v1.3.0 仍核对实际版本、基线和当前代状态。saola-cli v1.1.0 没有 `UPGRADE` 列，在旧版仍为 `Available` 时可能误报成功。依赖退出码的自动化应先更新 CLI。

---

#### saola resolve middleware / operator

如果本次改动可以同时保留额外的现场配置和满足新声明，控制器会自动处理。只有需要核对的变更才会出现 `Conflict`。它也可能出现在普通编辑中。升级命令带 `--wait` 时，遇到需要处理的冲突会提前返回非零退出码，并打印查询命令。

先查看受影响的资源、来源配置和字段位置。下面的命令只读取状态，不会提交变更。

```bash
saola resolve middleware my-redis -n my-ns
saola resolve operator my-redis-op -n my-ns
saola resolve middleware my-redis -n my-ns -o json
```

只有输出提供选择时，才使用其中一条命令。将示例中的 `$ID` 换成本次编号。这里的删除仅指所列配置项。

- 想继续使用现场的配置，执行 `saola resolve middleware my-redis -n my-ns --id "$ID" --keep-live --wait 2m`。本次撤回会保留该项，不会把它自动写进你的参数。若由包长期维护，请在包或实例中明确声明。
- 已核实这项配置应随本次更新移除，执行 `saola resolve middleware my-redis -n my-ns --id "$ID" --use-desired --wait 2m`。
- 没有可选命令时，核对现场和来源配置，在目标声明中写清要保留的内容，再按正常流程发布。不要删除实例、历史 Secret 或放宽资源归属校验。

预览隐藏业务值。编号仅适用于当前冲突。实例、目标或现场配置有变化时须重新核对。等待超时不会取消已经提交的选择。普通预览没有冲突或 JSON 输出为 `null`，只说明当前未报告冲突。仍须用 `get` 查看当前代次和发布结果，核对实际镜像、挂载和业务读写。可加 `--lang en` 查看英文说明。

此功能需要支持 `FieldConflict` 的控制器和包含 `resolve` 的 CLI。v1.3.0 CLI 没有此命令。旧客户端可通过显式补齐需要保留的声明继续发布。

---

#### saola create — Middleware

**语法**: `saola create -f <file> [flags]`

**说明**: 从指定的 YAML 文件读取 Middleware 清单并在集群中创建。命令会自动从已安装包中查找匹配 `spec.baseline` 的 MiddlewareBaseline，并补全以下 labels 和 `spec.operatorBaseline`：

- `middleware.cn/packagename`
- `middleware.cn/packageversion`
- `middleware.cn/component`
- `middleware.cn/definition`

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--file` | `-f` | string | 必填 | YAML 清单文件路径 |
| `--namespace` | `-n` | string | 空（取 manifest 中的值） | 覆盖清单中的 namespace |

**示例**:
```bash
saola create -f middleware.yaml
saola create -f middleware.yaml -n production
```

**注意事项**:
- `spec.baseline` 为必填字段，用于定位匹配的包和 baseline。
- 若已安装包中未找到匹配的 MiddlewareBaseline，命令会报错。
- 自动补全时分别读取 `spec.operatorBaseline.name` 和 `spec.operatorBaseline.gvkName`，只补缺失值。例如，清单只指定 `gvkName: secondary` 时，CLI 从基线补齐名称并保留 `secondary`。
- 创建后，CLI 在同一命名空间按 MO 的 `spec.baseline` 匹配 MID 的 `spec.operatorBaseline.name`。匹配的是基线名。找不到对应 MO 时会提示警告。
- Middleware 不会自动创建 MiddlewareOperator，需独立创建。

---

#### saola get middleware

**语法**: `saola get middleware [name] [flags]`

**说明**: 列出命名空间内的所有 Middleware 资源，或按名称获取单个资源。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `[name]` | - | 位置参数 | 可选 | 指定则获取单个资源 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--all-namespaces` | `-A` | bool | `false` | 跨所有命名空间列出 |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`wide`、`yaml`、`json`、`name` |

**示例**:
```bash
saola get middleware
saola get middleware my-redis
saola get middleware my-redis -o yaml
saola get middleware -A -o json
```

**注意事项**:
- 表格输出列：`NAME`、`NAMESPACE`、`BASELINE`、`STATE`、`VERSION`、`UPGRADE`、`AGE`。
- `VERSION` 是当前选中的包版本，`STATE` 和 `UPGRADE` 分别显示协调状态与升级结果。见[如何判断实例升级结果](#如何判断实例升级结果)。
- 查看失败详情可用 `saola get middleware <name> -n <ns> -o yaml`，读取 `status.conditions` 中 `type: Updating` 的 `message`。
- `wide` 格式额外显示 `LABELS` 列。
- `name` 格式输出 `middleware/<name>`。

---

#### saola describe middleware

**语法**: `saola describe middleware <name> [flags]`

**说明**: 获取单个 Middleware 资源并以可读格式输出其 spec、status 和 conditions。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | Middleware 资源名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |

**示例**:
```bash
saola describe middleware my-redis
saola describe middleware my-redis -n production
```

**输出内容**:
- Metadata：Name、Namespace、Age、Labels、Annotations
- Spec：Baseline、OperatorBaseline（Name/GvkName）、Configurations、PreActions
- Status：State、Reason、ObservedGeneration、CustomResources（Type/Phase/Replicas/Reason）
- Conditions：TYPE、STATUS、REASON、MESSAGE

---

#### saola upgrade middleware

**语法**: `saola upgrade middleware <name> [flags]`

**说明**: 通过在 Middleware CR 上设置 `middleware.cn/update` 和 `middleware.cn/baseline` 注解触发 OpenSaola 执行版本升级。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | Middleware 实例名称 |
| `--to-version` | - | string | 必填 | 目标包 `metadata.yaml` 的 `version`，不能为空 |
| `--baseline` | - | string | 空（保持当前值） | 目标 baseline 名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--wait` | - | duration | `0`（不等待） | 等待升级完成的超时时间 |

**示例**:
```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0
saola upgrade mw my-redis -n my-ns --to-version 2.0.0 --wait 5m
```

**注意事项**:
- 上例第二条命令可接续第一条仍在处理的请求。如果第一条已经结束，第二条可能再次触发发布。日常操作可直接执行带 `--wait` 的命令。
- 切包只修改 MID 的 `spec.baseline`，省略 `--baseline` 时沿用当前基线名。实例中显式声明的 `necessary`、`parameters`、`operatorBaseline`、`preActions` 和 `configurations` 保留。升级包不会自动替换 `spec.necessary.version`。目标基线的默认值和渲染逻辑仍可能改变实际资源。
- 等待、失败和旧版兼容见[如何判断实例升级结果](#如何判断实例升级结果)。

---

#### saola delete middleware

**语法**: `saola delete middleware <name> [flags]`

**说明**: 按名称删除 Middleware 资源。资源不存在时静默跳过。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | Middleware 资源名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--wait` | - | duration | `0`（不等待） | 等待删除完成的超时（每 2 秒轮询） |

**示例**:
```bash
saola delete middleware my-redis
saola delete middleware my-redis -n production
saola delete middleware my-redis --wait 2m
```

---

### 3.3 Operator 管理

使用 `saola get operator`、`saola describe operator`、`saola upgrade operator` 和 `saola delete operator` 管理 Operator；资源类型可简写为 `op`。创建使用 `saola create -f <file>`。

---

#### saola create — MiddlewareOperator

**语法**: `saola create -f <file> [flags]`

**说明**: 从 YAML 文件读取 MiddlewareOperator 清单并在集群中创建。命令会自动从已安装包中查找匹配 `spec.baseline` 的 MiddlewareOperatorBaseline，并补全四个必需的 labels。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--file` | `-f` | string | 必填 | YAML 清单文件路径 |
| `--namespace` | `-n` | string | 空 | 覆盖清单中的命名空间 |

**示例**:
```bash
saola create -f operator.yaml
saola create -f operator.yaml --namespace my-ns
```

**注意事项**:
- 创建前会检查同名资源是否已存在，已存在则报错。
- 若已安装包中未找到匹配的 MiddlewareOperatorBaseline，命令会报错。
- `namespace` 为必填项：必须通过 `--namespace`、manifest 中的 namespace 或全局配置提供。

---

#### saola get operator

**语法**: `saola get operator [name] [flags]`

**说明**: 列出或查询 MiddlewareOperator 资源。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `[name]` | - | 位置参数 | 可选 | 指定则获取单个资源 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--all-namespaces` | `-A` | bool | `false` | 跨所有命名空间列出 |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`wide`、`yaml`、`json`、`name` |

**示例**:
```bash
saola get operator
saola get operator redis-operator -n my-ns
saola get operator -A -o yaml
```

**注意事项**:
- 表格输出列：`NAME`、`NAMESPACE`、`BASELINE`、`STATE`、`READY`、`RUNTIME`、`VERSION`、`UPGRADE`、`AGE`。
- `READY` 和 `RUNTIME` 描述 MO 主 Deployment。`VERSION` 和 `UPGRADE` 描述包版本和发布结果。见[如何判断实例升级结果](#如何判断实例升级结果)。
- 查看失败详情可用 `saola get operator <name> -n <ns> -o yaml`，读取 `status.conditions` 中 `type: Updating` 的 `message`。
- `wide` 格式额外显示 `LABELS` 列。
- 单个资源查询时 namespace 为必填项。

---

#### saola describe operator

**语法**: `saola describe operator <name> [flags]`

**说明**: 打印 MiddlewareOperator 的完整 spec、status、conditions 及每个 operator 的 Deployment 状态。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | MiddlewareOperator 资源名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间（必填） |

**示例**:
```bash
saola describe operator redis-operator -n my-ns
```

**输出内容**:
- Metadata：Name、Namespace、Labels、Annotations、Created
- Spec：Baseline、PermissionScope、Configurations、PreActions（含 fixed/exposed 属性）
- Status：State、Ready、Runtime、OperatorAvailable、Reason、ObservedGeneration
- Conditions：TYPE、STATUS、REASON、MESSAGE
- OperatorStatus：每个 Deployment 的 Replicas、Ready、Available、Updated、Conditions
- Finalizers

---

#### saola upgrade operator

**语法**: `saola upgrade operator <name> [flags]`

**说明**: 通过设置 `middleware.cn/update` 和 `middleware.cn/baseline` 注解触发 Controller 执行升级。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | MiddlewareOperator 实例名称 |
| `--to-version` | - | string | 必填 | 目标包 `metadata.yaml` 的 `version`，不能为空 |
| `--baseline` | - | string | 空（保留当前 Baseline） | 升级目标 Baseline 名称 |
| `--namespace` | `-n` | string | 空（必填） | 目标命名空间 |
| `--wait` | - | duration | `0`（不等待） | 等待升级完成的超时时间 |

别名：`op`

**示例**:
```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
```

**注意事项**:
- `--baseline` 使用目标 Operator 基线名。切包后，MO 选择该基线，保留 `globe` 和 `preActions`。会清除实例级 `deployment`、`permissionScope`、`permissions` 和 `configurations` 覆盖。升级前记录所需配置，核对目标基线，按需重新声明。
- 等待 MO 主 Deployment 就绪后再升级原 MID。两类资源使用相同的等待和重试规则，见[如何判断实例升级结果](#如何判断实例升级结果)。

---

#### saola delete operator

**语法**: `saola delete operator <name> [flags]`

**说明**: 按名称删除 MiddlewareOperator。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | MiddlewareOperator 资源名称 |
| `--namespace` | `-n` | string | 空（必填） | 目标命名空间 |
| `--wait` | - | duration | `0`（不等待） | 等待删除完成的超时时间（Finalizer 清理可能需时间） |

**示例**:
```bash
saola delete operator redis-operator --namespace my-ns
saola delete operator redis-operator -n my-ns --wait 2m
```

**注意事项**:
- 资源不存在时静默跳过。
- `--wait` 通过每 2 秒轮询检查对象是否已从集群中完全移除。

---

### 3.4 Baseline 管理

使用 `saola get baseline [name] --package <package>` 查询 Baseline，资源类型可简写为 `bl`。

按名称查询目前仅支持 `middleware` 和 `operator`；Action Baseline 使用 `saola get baseline --package <package> --kind action` 列表查询。

CLI 逐文档读取 `baselines/` 和 `actions/` 下的 YAML，按文件路径和文档顺序识别 `middleware.cn/v1` 中的对应类型。文件创建和交互创建只查找已启用的包，并复用一次列表请求中的内容和标签。

---

#### saola get baseline <name>

**语法**: `saola get baseline <name> [flags]`

**说明**: 从已安装的中间件包中按名称获取单个 MiddlewareBaseline 或 MiddlewareOperatorBaseline。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | Baseline 名称 |
| `--package` | - | string | 必填 | 要查询的包名 |
| `--kind` | - | string | `middleware` | Baseline 类型：`middleware`、`operator` |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`yaml`、`json` |

**示例**:
```bash
saola get baseline default --package redis-v1
saola get baseline default --package redis-v1 --kind operator -o yaml
```

---

#### saola get baseline（列表）

**语法**: `saola get baseline [flags]`（别名：`saola get bl`）

**说明**: 列出指定已安装包中所有 MiddlewareBaseline、MiddlewareOperatorBaseline 或 MiddlewareActionBaseline。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--package` | - | string | 必填 | 要查询的包名 |
| `--kind` | - | string | `middleware` | Baseline 类型：`middleware`、`operator`、`action` |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`yaml`、`json` |

**示例**:
```bash
saola get baseline --package redis-v1
saola get baseline --package redis-v1 --kind middleware
saola get baseline --package redis-v1 --kind operator
saola get baseline --package redis-v1 --kind action
```

**注意事项**:
- 表格输出列（middleware/operator）：`NAME`、`OPERATOR`、`CONFIGURATIONS`、`PREACTIONS`。
- 表格输出列（action）：`NAME`。
- 无结果时输出 "No xxx baselines found."。

---

### 3.5 Action 管理

使用 `saola run` 触发操作，使用 `saola get action` 和 `saola describe action` 查看结果；资源类型可简写为 `act`。

---

#### saola get action

**语法**: `saola get action [name] [flags]`

**说明**: 列出命名空间内的所有 MiddlewareAction，或按名称获取单个资源。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `[name]` | - | 位置参数 | 可选 | 指定则获取单个资源 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--all-namespaces` | `-A` | bool | `false` | 跨所有命名空间列出 |
| `--output` | `-o` | string | `table` | 输出格式：`table`、`yaml`、`json` |

**示例**:
```bash
saola get action
saola get action my-action-1234567890
saola get action -A
saola get action my-action-1234567890 -o yaml
```

**注意事项**:
- 表格输出列：`NAME`、`MIDDLEWARE`、`BASELINE`、`STATE`、`AGE`。
- `-A` 时额外显示 `NAMESPACE` 列。

---

#### saola describe action

**语法**: `saola describe action <name> [flags]`

**说明**: 按名称获取 MiddlewareAction 并以可读格式展示其完整状态和事件信息。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<name>` | - | 位置参数 | 必填 | MiddlewareAction 名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |

**示例**:
```bash
saola describe action my-action-1234567890
saola describe action my-action-1234567890 -n my-namespace
```

**输出内容**:
- Metadata：Name、Namespace、Created
- Spec：Middleware、Baseline、Necessary（格式化的 JSON）
- Status：State、Reason、ObservedGeneration
- Conditions：TYPE、STATUS、REASON、MESSAGE

---

#### saola run

**语法**: `saola run <baseline> --middleware <name> [flags]`

**说明**: 创建一个 MiddlewareAction CR，对指定 Middleware 实例触发一次性运维操作。API Server 以 baseline 名称为前缀生成唯一的 Action 名称。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--middleware` | - | string | 必填 | 关联的 Middleware 实例名 |
| `<baseline>` | - | 位置参数 | 必填 | MiddlewareActionBaseline 名称 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--params` | - | string array | 空 | `key=value` 格式的操作参数，可逗号分隔或重复使用 |
| `--wait` | - | duration | `0`（不等待） | 等待操作完成的超时时间 |

**示例**:
```bash
saola run redis-backup --middleware my-redis
saola run redis-restore --middleware my-redis --params src=backup-001 --wait 5m
```

**注意事项**:
- `--params` 支持完整 JSON 对象和键值对：
  - 多次指定：`--params key1=val1 --params key2=val2`
  - 逗号分隔：`--params k1=v1,k2=v2`
  - 结构化值：`--params 'resource={"redis":{"replicas":5}}'`
  - 完整 JSON，可保留布尔类型及字符串内的逗号：`--params '{"dryRun":true,"note":"a,b"}'`
- 参数会被序列化为 JSON 存入 `spec.necessary` 字段。
- API 服务器为每次操作生成独立的 Action 名。`--wait` 按创建结果中的名字轮询 `status.state`，`Available` 为成功，`Unavailable` 为失败。超时后用 `saola get action <实际名称> -n <命名空间>` 查询。重新执行 `run` 会创建新的操作。

---

### 3.6 顶层命令

顶层动词命令提供 kubectl 风格的跨资源入口；包操作还支持 `saola package` / `saola pkg` 写法。

---

#### saola build

`saola build` 等价于 `saola package build`。

**语法**: `saola build <pkg-dir> [--output/-o <path>]`

---

#### saola install

`saola install` 等价于 `saola package install`。

**语法**: `saola install <pkg-dir> [--name <name>] [--wait <duration>] [--dry-run]`

---

#### saola disable

`saola disable package` 等价于 `saola package disable`。

**语法**: `saola disable package <name>`

---

#### saola uninstall

`saola uninstall` 等价于 `saola package uninstall`，也支持 `saola uninstall package <name>`。

**语法**: `saola uninstall <name> [--wait <duration>]` 或 `saola uninstall package <name> [--wait <duration>]`

---

#### saola upgrade

`saola upgrade` 是多功能升级命令，支持包升级和实例升级两种模式：

- **包升级**：`saola upgrade <pkg-dir> [--name <name>] [--wait <duration>]`
  - 等价于 `saola package upgrade`
- **实例升级**：通过子命令路由
  - `saola upgrade middleware <name> --to-version <v> [--baseline <b>] [-n <ns>] [--wait <d>]`
  - `saola upgrade operator <name> --to-version <v> [--baseline <b>] [-n <ns>] [--wait <d>]`
  - 别名：`mw`、`mid`、`op`

当第一个参数不是已知子命令（`middleware`/`mw`/`mid`/`operator`/`op`）时，自动走包升级路径。

---

#### saola delete

`saola delete` 通过资源类型子命令路由到各类资源的删除逻辑。

**语法**: `saola delete <resource-type> <name> [flags]`

**支持的资源类型**:

| 类型 | 别名 | 说明 |
|------|------|------|
| `middleware` | `mw`, `mid` | 删除 Middleware 资源 |
| `operator` | `op` | 删除 MiddlewareOperator 资源 |

**额外 Flag**:
- `--dry-run`：仅打印将要删除的资源，不实际执行
- `--namespace` / `-n`：目标命名空间
- `--wait`：等待删除完成的超时时间

**示例**:
```bash
saola delete middleware my-redis
saola delete mw my-redis -n production
saola delete operator redis-operator -n my-ns --wait 2m
saola delete middleware my-redis --dry-run
```

---

#### saola get

`saola get` 是统一的资源查询入口，通过资源类型子命令路由。

**语法**: `saola get <resource-type> [name] [flags]`

**支持的资源类型**:

| 类型 | 别名 | 说明 |
|------|------|------|
| `middleware` | `mw`, `mid` | Middleware 资源 |
| `operator` | `op` | MiddlewareOperator 资源 |
| `action` | `act` | MiddlewareAction 资源 |
| `baseline` | `bl` | Baseline 资源（需 `--package`） |
| `package` | `pkg` | 已安装的中间件包 |
| `all` | - | 聚合输出 middleware、operator 和 action |

**示例**:
```bash
saola get middleware
saola get mw my-redis -o yaml
saola get operator -A
saola get action -n my-ns
saola get baseline --package redis-v1 --kind operator
saola get package --component redis
saola get package redis-v1
saola get all -n my-ns
```

**注意事项**:
- `saola get package [name]` 只读取包 Secret 元数据；无 name 时列出包，可用 `--component` 和 `--version` 过滤。查看归档文件内容使用 `saola inspect <name>`。
- `saola get baseline [name]`：有 name 时查询单个 Baseline，无 name 时列出包内 Baseline。
- `saola get all` 的表格按类型分段。`-o json` 和 `-o yaml` 输出一个 `v1/List`，`-o name` 每行输出一个资源名，不含分段标题。

---

#### saola describe

`saola describe` 通过资源类型子命令显示资源详情。

**语法**: `saola describe <resource-type> <name> [flags]`

**支持的资源类型**:

| 类型 | 别名 |
|------|------|
| `middleware` | `mw`, `mid` |
| `operator` | `op` |
| `action` | `act` |

**示例**:
```bash
saola describe middleware my-redis
saola describe mw my-redis -n production
saola describe operator redis-operator -n my-ns
saola describe action my-action-1234567890
```

---

#### saola inspect

`saola inspect` 等价于 `saola package inspect`。

**语法**: `saola inspect <name> [-o table|yaml|json]`

---

#### saola create（含交互式模式）

`saola create` 支持两种模式：

- **文件模式**：`saola create -f <file> [-n <namespace>] [--dry-run]`
  - 自动检测 YAML 中的 `kind` 字段，路由到 Middleware 或 MiddlewareOperator 创建逻辑
  - 支持的 kind：`Middleware`、`MiddlewareOperator`
- **交互式模式**：`saola create`（不带 `-f`）
  - 进入终端引导式创建流程（详见第 7 章）

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--file` | `-f` | string | 空 | YAML 文件路径；为空时进入交互模式 |
| `--namespace` | `-n` | string | 空 | 覆盖清单中的命名空间 |
| `--dry-run` | - | bool | `false` | 仅打印将创建的资源（仅文件模式） |

**示例**:
```bash
# 交互式创建
saola create

# 从文件创建
saola create -f middleware.yaml
saola create -f operator.yaml -n production
saola create -f middleware.yaml --dry-run
```

每个文件只接受一个资源。用 `---` 分隔多个资源时，命令会在写入集群前报错。空文档和纯注释文档可以保留。这条限制适用于 `create -f`。包内的基线文件可以有多个 YAML 文档。

`--dry-run` 必须搭配 `-f`。CLI 在本地校验资源类型、API 版本和 Kubernetes 名称，然后打印资源类型及名称。历史清单省略 `apiVersion` 时使用 `middleware.cn/v1`。填写 `metadata.name` 或 `metadata.generateName` 均可。使用后者时，预演显示前缀，实际创建返回集群生成的名称。服务端字段校验及包、Baseline 匹配在实际创建时执行。

---

#### saola run

`saola run` 触发一次性运维操作，baseline 名称作为位置参数传入。

**语法**: `saola run <baseline> --middleware <name> [flags]`

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `<baseline>` | - | 位置参数 | 必填 | MiddlewareActionBaseline 名称 |
| `--middleware` | - | string | 必填 | 关联的 Middleware 实例名 |
| `--namespace` | `-n` | string | 空 | 目标命名空间 |
| `--params` | - | string array | 空 | `key=value` 格式的操作参数 |
| `--wait` | - | duration | `0` | 等待操作完成 |

**示例**:
```bash
saola run redis-backup --middleware my-redis
saola run redis-restore --middleware my-redis --params src=backup-001 --wait 5m
```

---

#### saola version

**语法**: `saola version [-o json|yaml]`

**说明**: 打印 saola-cli 的版本号、构建时间和 Git 提交信息。

**参数/Flags**:

| 名称 | 缩写 | 类型 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--output` | `-o` | string | 空（人类可读格式） | 输出格式：`json`、`yaml` |

**示例**:
```bash
saola version
saola version -o json
```

**输出示例**（默认格式）:
```
Version: v1.0.0
Git Commit: abc1234
Build Date: 2026-01-01T00:00:00Z
```

---

### 3.7 中间件包镜像导出与导入

`saola images export <pkg-dir>` 从本地中间件包目录发现镜像引用并导出镜像归档；`saola images import <archive>` 将归档中的镜像推送到目标仓库。两者不需要连接 Kubernetes 集群。`saola build` 生成的包文件不包含这些镜像，离线交付时需要分别准备包和镜像归档。

#### 导出并交付到离线仓库

安装 `skopeo`，并使用 `skopeo login` 登录需要认证的源仓库。以下仓库地址均为示例，请替换为实际地址：

```bash
skopeo login registry.example.com

# 查看包中发现的镜像和候选来源，不探测仓库、不下载镜像
saola images export ./redis -r registry.example.com/middleware --dry-run

# 按声明顺序尝试候选仓库，默认保留镜像的多架构清单
saola images export ./redis \
  -r registry.example.com/middleware \
  -r registry-backup.example.com/middleware \
  -o redis-images.tar
```

成功后同时交付 `redis-images.tar` 和 `redis-images.tar.lock.json`。锁定清单保存导入所需的镜像名称；重命名或单独存放时，使用 `--lock-file` 指定对应清单。导入和预演都会核对锁定清单与归档索引的镜像集合，有差异时会列出缺项并在推送前退出。

在能够访问目标仓库的机器上安装 `skopeo`，复制上述两个文件，然后执行：

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

导入目标为 `<目标仓库>/<镜像名>:<tag>`，例如 `registry.internal.example.com/middleware/redis:7.2.4`。`images import` 执行仓库推送；加载到本机 Docker 请使用下方的 Docker 归档方式。导入不会修改中间件包中的镜像配置，部署时仍需配置对应的目标仓库。

#### 选择归档格式

| `--format` | 导出依赖 | 用途与架构行为 |
|------------|----------|----------------|
| `skopeo`（默认） | skopeo | 供 `saola images import` 使用的 OCI 归档；默认 `--platform all --multi-arch=true` 保留多架构清单 |
| `docker` | Docker 或 nerdctl | 单平台归档，使用 `docker load` / `nerdctl load`；显式指定 `--platform` |
| `docker-multi` | skopeo | 根级 OCI 归档，默认要求 `linux/amd64,linux/arm64`；使用启用了 containerd image store 的现代 Docker 加载 |

```bash
# 传统 Docker：按平台分别导出
saola images export ./redis -r registry.example.com/middleware \
  --format docker --platform linux/amd64 -o redis-amd64.tar
docker load -i redis-amd64.tar

# 现代 Docker：同时交付 AMD64 和 ARM64
saola images export ./redis -r registry.example.com/middleware \
  --format docker-multi --platforms linux/amd64,linux/arm64 \
  -o redis-multi.tar
docker load -i redis-multi.tar
```

`docker-multi` 会检查每个镜像是否包含所有指定平台，候选仓库缺架构时尝试下一个。默认情况下，存在无法满足平台要求的镜像就会失败。`docker` 和 `docker-multi` 归档不适用于当前的 `saola images import`；需要推送离线仓库时使用默认 `skopeo` 格式。

#### 导出参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-r, --repository` | 必填 | 候选仓库，可重复或用逗号分隔，按顺序探测 |
| `-o, --output` | `<name>-<version>-images.tar` | 镜像归档路径；此处不是查询命令的输出格式 |
| `--lock-file` | `<output>.lock.json` | 锁定清单输出路径 |
| `--format` | `skopeo` | `skopeo`、`docker` 或 `docker-multi` |
| `--platform` | `all` | `skopeo` / `docker` 的平台选择，如 `linux/amd64` |
| `--platforms` | `linux/amd64,linux/arm64` | `docker-multi` 必须包含的平台 |
| `--multi-arch` | `true` | skopeo 导出时保留多架构清单 |
| `--insecure` | `false` | 跳过仓库 TLS 校验；docker 格式使用此参数时也需要 skopeo |
| `--skip-missing` | `false` | 允许仅导出已解析的镜像，产物可能不完整；全部未命中仍失败 |
| `--dry-run` | `false` | 仅列出候选，不检查仓库是否存在镜像，也不生成归档和锁定清单 |
| `--timeout` | `30s` | 单个镜像探测超时 |

导出使用实际后端工具的登录凭据，没有 `--creds` 参数。使用 Docker 或 nerdctl 后端时，先通过对应工具登录源仓库。`--insecure` 不会跳过身份认证。

#### 导入参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-r, --repository` | 必填 | 单个目标仓库路径 |
| `--lock-file` | `<archive>.lock.json` | 与归档匹配的镜像锁定清单，缺失时报错 |
| `--creds` | 空 | 目标仓库凭据，格式 `user:password`；也可预先执行 `skopeo login` |
| `--platform` | `all` | 导入平台，如 `linux/amd64` |
| `--multi-arch` | `true` | 推送时保留多架构清单 |
| `--insecure` | `false` | 跳过目标仓库 TLS 校验 |
| `--dry-run` | `false` | 核对锁定清单和归档索引，列出目标镜像，不推送 |

导入使用 `skopeo` 格式的归档和配套的 `.lock.json`。正式导入会在推送第一个镜像前比对锁定清单与 `images/index.json` 的标签集合。若有缺项或多余标签，请使用同一次导出的两个文件。预览通过只说明索引匹配，仍需在目标仓库验证实际镜像。

#### 镜像发现范围

已引用的配置使用各基线传入的参数渲染。镜像名与仓库前缀分开填写时，CLI 依据模板选择镜像版本，过滤缺少名称或含空路径段的候选。指定单一平台时，若首个候选仓库缺少所需架构，CLI 会尝试后续仓库。

当前发现逻辑基于 `metadata.app.version` 和 necessary 参数默认值渲染包内容，不能穷举非默认条件分支，也没有 `--set` / `--values` 参数。离线交付前需另外盘点可选功能、条件分支、升级任务和 CRD 默认镜像；`--dry-run` 输出不等于所有场景的完整镜像清单。

---

### 3.8 本地包校验

`saola validate <pkg-dir>`（等价于 `saola package validate`）检查 `metadata.yaml`、YAML 文档、OpenSaola CR 结构和 MiddlewareConfiguration 模板渲染结果，不连接集群。CLI 用各个基线的表单样例先展开 parameters，再展开它引用的 Configuration values。校验失败返回非零退出码。通过时输出文件、文档和配置模板数。缺少实例输入或依赖 PreAction 写入的值会列在 `deferred` 中，便于部署时复验。

```bash
saola validate ./redis
saola package validate ./redis -o json
```

`-o, --output` 支持 `table`（默认摘要）、`yaml`、`json`。`saola build` 和 `saola upgrade <pkg-dir>` 会先执行包校验；安装前也可以显式运行上述命令。此校验不代替实际部署和中间件功能验收。

### 3.9 命令帮助与 Shell 补全

```bash
saola --help
saola help images export
saola --lang en images export --help

# 为当前 Bash 会话启用补全
source <(saola completion bash)

# 为当前 Zsh 会话启用补全
# 首次使用时先初始化 Zsh 补全
autoload -Uz compinit && compinit
source <(saola completion zsh)
```

还支持 `saola completion fish` 和 `saola completion powershell`。使用 `saola completion <shell> --help` 查看对应 Shell 的持久化安装说明。命令与参数以当前二进制的 `--help` 为准。

---

## 4. 包（Package）规范

### 4.1 TAR 包格式和目录结构

saola-cli 将本地目录打包为 zstd 压缩的 TAR 归档。TAR 内部根目录前缀为 `<name>-<version>/`，以便 OpenSaola 的 `ReadTarInfo` 正确剥离首层路径。

**预期目录结构**：

```
<pkg-dir>/
  metadata.yaml          # 包元数据（必需）
  baselines/             # Middleware/Operator/Action Baseline 定义
  configurations/        # 配置模板
  actions/               # Action 模板
  crds/                  # CRD 定义
  manifests/             # 平台前端配置文件
```

`manifests/` 目录包含平台前端使用的配置文件（如参数表单定义 `parameters.yaml`、国际化 `i18n.yaml`、版本规则 `middlewareversionrule.yaml`、隐藏菜单 `hiddenmenus.yaml`），该目录内容不被 OpenSaola 直接处理，由平台前端组件消费。

**打包规则**：
- 隐藏文件和目录（以 `.` 开头，如 `.git`、`.DS_Store`）会被自动跳过。
- 仅打包普通文件，目录本身不存入 TAR。
- 路径分隔符统一为 `/`（跨平台兼容）。
- 使用 `packages.Compress()` 进行 zstd 压缩。

### 4.2 metadata.yaml 要求

```yaml
name: redis                      # 必填：包名称
version: "1.0.0"                 # 必填：包版本
app:
  version: ["7.2.0", "7.2.1"]   # 支持的应用版本列表
  deprecatedVersion: []          # 已废弃的版本列表
owner: "team-a"                  # 包所有者
type: "cache"                    # 包类型（合法值：db / mq / cache / search / storage）
description: "Redis package"     # 包描述
```

**必填字段**：`name`、`version`。缺少时 `PackDir()` 会返回错误。

### 4.3 包状态机

包通过 Secret 上的 Labels 和 Annotations 管理状态：

| 阶段 | 观察结果 | 处理方式 |
|---|---|---|
| 暂存 | 不可变 Secret 带 `middleware.cn/project=saola-cli-staging`，尚无安装请求 | CLI 检查同组件同版本的名称冲突。中断后用原名称和原内容执行 `saola upgrade <目录>`。 |
| 激活 | CLI 将项目标签改为 `opensaola`，写入 `middleware.cn/install=true` | 控制器安装后将 `middleware.cn/enabled` 置为 `true`。安装被拒时查看 `middleware.cn/installError`。 |
| 切换 | 新包启用、旧包停用，两个版本的归档仍在 | 单独升级 MO、MID。停用包仍可被原实例引用。 |
| 卸载 | CLI 检查实例引用，添加清理 finalizer 并请求删除 Secret | 控制器再次检查引用，清理成功后释放 finalizer。若仍有引用，查看 `middleware.cn/uninstallError`。 |

---

## 5. Secret 结构

### 5.1 包安装后生成的 Secret

以下是 CLI 在暂存结束后提交安装请求时的 Secret 示例。安装成功后，控制器会更新启用标签并清除安装请求。

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: <name>-<version>         # 默认，可通过 --name 覆盖
  namespace: middleware-operator  # pkg-namespace
  labels:
    middleware.cn/project: opensaola
    middleware.cn/component: <metadata.name>
    middleware.cn/packageversion: <metadata.version>
    middleware.cn/packagename: <secret-name>
    middleware.cn/enabled: "false"
  annotations:
    middleware.cn/install: "true"
immutable: true
data:
  package: <zstd-compressed-tar-bytes>
```

### 5.2 Secret Labels 和 Annotations

**Labels**:

| Label Key | 值 | 说明 |
|-----------|------|------|
| `middleware.cn/project` | `opensaola` | 新发布包使用此值。查询也兼容 `zeus-operator` |
| `middleware.cn/component` | `<metadata.name>` | 中间件组件名称（如 `redis`） |
| `middleware.cn/packageversion` | `<metadata.version>` | 包版本号 |
| `middleware.cn/packagename` | `<secret-name>` | 包 Secret 名称 |
| `middleware.cn/enabled` | `"true"` / `"false"` | 包是否已成功安装并启用 |

**Annotations**:

| Annotation Key | 值 | 说明 |
|----------------|------|------|
| `middleware.cn/install` | `"true"` | 触发安装 |
| `middleware.cn/uninstall` | `"true"` | 触发兼容的软卸载路径 |
| `middleware.cn/installError` | 错误信息 | 安装失败时由 operator 设置 |
| `middleware.cn/uninstallError` | 错误信息 | 卸载失败时由 operator 设置 |

**Finalizers**:

| Finalizer | 说明 |
|-----------|------|
| `middleware.cn/package-secret-cleanup` | 包 Secret 删除保护；OpenSaola 清理包资源并删除 MiddlewarePackage 后移除 |

### 5.3 Secret data 字段

| Key | 说明 |
|-----|------|
| `package`（`packages.Release` 常量，值为 `"package"`） | zstd 压缩的 TAR 归档字节内容 |

`immutable: true` 保护已发布的归档内容。新版本使用独立的包 Secret，同名同内容的包可复用已有 Secret。

---

## 6. 完整工作流示例

### 6.1 从零开始的完整流程

以下示例使用已安装 OpenSaola 的测试集群。准备好命名空间 `my-ns` 和两个实例清单。示例包的 `metadata.yaml` 中，`name` 为 `redis`，`version` 从 `1.0.0` 升到 `2.0.0`。用实际包版本和资源名替换示例值。

```bash
saola validate ./my-redis-pkg
saola install ./my-redis-pkg --wait 5m
saola get baseline --package redis-1.0.0
saola get baseline --package redis-1.0.0 --kind operator
```

如果实例需要 Operator，先创建 MO 并确认主 Deployment 就绪。MID 的 `spec.operatorBaseline.name` 应匹配 MO 的 `spec.baseline`。无需 Operator 的实例跳过下文的 MO 操作。

```bash
saola create -f operator.yaml -n my-ns
saola get operator my-redis-op -n my-ns
```

创建 MID，确认服务可读写，记录一条升级后可以校验的数据。

```bash
saola create -f middleware.yaml -n my-ns
saola get all -n my-ns
saola describe middleware my-redis -n my-ns
```

### 6.2 包生命周期

检查目标包并发布。包的 `--wait` 到启用为止。此时实例仍可能使用 `1.0.0`，保留旧包。

```bash
saola validate ./redis-pkg-v2
saola upgrade ./redis-pkg-v2 --wait 5m
saola get package redis-2.0.0
saola get baseline --package redis-2.0.0 --kind operator
saola get baseline --package redis-2.0.0
```

### 6.3 先升级 MO 再升级 MID

本例两个版本使用相同的基线名。若基线更名，核对兼容性后用 `--baseline` 指定目标。先确认新 Operator 支持现有实例，再升级 MO。

```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
saola get operator my-redis-op -n my-ns
```

确认 MO 升级成功且主 Deployment 已就绪，再升级 MID。

```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0 --wait 5m
saola get middleware my-redis -n my-ns
```

按[如何判断实例升级结果](#如何判断实例升级结果)核对 `UPGRADE`、`VERSION` 和 `BASELINE`。再检查工作负载与服务端点，读回升级前写入的数据。若升级失败，先查 `Updating.message`，保留源归档。

### 6.4 清理测试实例

**仅在结束测试并确认数据可以删除时执行。** 先删除测试 MID。

```bash
saola delete middleware my-redis -n my-ns --wait 2m
```

确认其受管资源已清理，且没有其他实例依赖该 Operator，再删除测试 MO。

```bash
saola delete operator my-redis-op -n my-ns --wait 2m
```

卸载包前，用 `saola get middleware -A` 和 `saola get operator -A` 核对所有命名空间的引用。确认没有实例仍依赖旧包且已无需用它回退后，才可执行 `saola uninstall redis-1.0.0 --wait 5m`。

### 6.5 中间件包与镜像离线交付

本例将本地 `./redis-pkg` 及其镜像交付到离线环境。源仓库为 `registry.example.com/middleware`，目标为 `registry.internal.example.com/middleware`，请替换为实际地址。源机器能拉取镜像；目标机器能访问内网镜像仓库及已安装 OpenSaola 的 Kubernetes 集群。两台机器均安装 saola 和 skopeo。

**第一步：源环境检查并导出。**

```bash
saola validate ./redis-pkg
skopeo login registry.example.com
saola images export ./redis-pkg -r registry.example.com/middleware --dry-run
saola images export ./redis-pkg \
  -r registry.example.com/middleware -o redis-images.tar
```

`--dry-run` 用于检查候选引用，真正的镜像探测和下载发生在下一条导出命令。另行核对可选功能和非默认条件分支的镜像，发现范围见第 3.7 节。

**第二步：传递交付内容。** 将以下内容一起复制到目标机器的工作目录：

- `redis-pkg/`：完整中间件包目录，供 `saola install` 使用。
- `redis-images.tar`：镜像归档。
- `redis-images.tar.lock.json`：与归档匹配的镜像锁定清单。

当前 `install` 接受包目录。若另用 `saola build` 生成 `.pkg` 作为交付制品，不要直接把 `.pkg` 路径当作安装目录传入。

**第三步：目标环境导入镜像。**

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

**第四步：配置镜像仓库并安装包。** 按该中间件包的 README 配置实际使用的镜像仓库，使部署引用与上一步导入目标一致；`images import` 不会自动改写包或实例配置。确认 kubeconfig 指向目标集群后执行：

```bash
saola validate ./redis-pkg
saola install ./redis-pkg --name redis-offline \
  --pkg-namespace middleware-operator --wait 5m
saola get package redis-offline
saola get baseline --package redis-offline --kind operator
saola get baseline --package redis-offline --kind middleware

# 交互式选择该包的 Baseline，创建所需 Operator 和中间件实例
saola create
saola get all -n my-ns
```

`redis-offline` 是本例显式指定的包 Secret 名称；`my-ns` 替换为创建实例时选择的命名空间。需要独立 Operator 的包先创建 Operator，再创建中间件实例。包安装成功后，还需检查实例状态并按中间件协议验证可用性。

---

## 7. 交互式创建详解

### 7.1 交互流程

运行 `saola create`（不带 `-f` 参数）进入交互式创建模式，使用 charmbracelet/huh 库实现终端表单。

**Middleware 创建流程**：

1. **选择资源类型**：Middleware 或 MiddlewareOperator
2. **选择中间件组件**：若已安装包中包含多个组件（如 Redis、PostgreSQL），先选择组件类型
3. **选择 Baseline**：在选定组件下选择具体的 MiddlewareBaseline
4. **填写元数据**：输入实例名称和命名空间
5. **填写 necessary 参数**：根据 baseline 的 `spec.necessary` JSON Schema 动态生成表单
6. **YAML 预览**：显示将要创建的完整 Middleware YAML
7. **确认创建**：确认后实际创建资源

**MiddlewareOperator 创建流程**：

1. **选择资源类型**：选择 MiddlewareOperator
2. **选择中间件组件**：同上
3. **选择 OperatorBaseline**：在选定组件下选择 MiddlewareOperatorBaseline
4. **填写元数据**：输入实例名称和命名空间
5. **配置 Globe**：若 baseline 包含 `spec.globe`（镜像仓库配置），逐字段展示可编辑输入框，预填 baseline 默认值；仅当用户修改了至少一个值时才写入 `mo.spec.globe`
6. **YAML 预览**：显示完整的 MiddlewareOperator YAML
7. **确认创建**

### 7.2 JSON Schema 支持

#### 逐层 YAML 表单

根节点同时包含 `schema.type: object` 和对象形式的 `uiSchema` 时，CLI 按逐层 YAML 表单解析 `MiddlewareBaseline.spec.necessary`。请搭配支持该格式的 OpenSaola 控制器使用。OpenSaola v1.7.0 请继续使用旧版包。

```yaml
# MiddlewareBaseline.spec.necessary
schema: {type: object}
uiSchema: {"ui:order": [replicas, volumes, repository]}
replicas:
  schema: {type: integer, enum: [2, 4], default: 2}
  uiSchema: {"ui:widget": select}
volumes:
  schema:
    type: array
    minItems: 1
    items:
      type: object
      properties:
        size: {type: string, pattern: '^[0-9]+Gi$'}
        storageClass: {type: string, minLength: 1}
  uiSchema:
    items: {"ui:order": [size, storageClass]}
repository:
  schema: {type: string}
  uiSchema: {"ui:widget": hidden}
```

`saola create` 按字段顺序提示输入，保留数值、布尔值、空字符串和数组。固定长度的数组直接填写各项，其他数组先选择长度。下拉菜单支持 `enum` 和带 `const` 的 `oneOf`。密码输入和 YAML 预览均会遮蔽密码。隐藏字段缺少默认值时仍需填写，例如部署环境的镜像仓库。

实例只提交业务值。所有声明的业务字段都应提供，包括数组元素中的字段。表单的 `required` 列表仅用作 UI 提示。交互创建会在预览前校验完整对象，包括跨字段条件。使用 `saola create -f` 时直接在清单中提供以下形式的值，CLI 不会补默认值。

```yaml
# Middleware.spec.necessary
replicas: 2
volumes:
  - size: 20Gi
    storageClass: standard
repository: registry.example.com/middleware
```

`validate`、`build`、目录升级和镜像发现使用离线样例渲染模板。样例不会写入实例。遇到无法自动生成样例的约束时，请在字段的 `schema` 中提供符合约束的 `default` 或 `examples`，请勿使用真实密码。镜像发现仅覆盖渲染时选中的分支。

#### 旧版 JSON 字符串表单

旧版字段继续按以下规则解析。

| 类型 | 表单组件 | 验证规则 |
|------|----------|----------|
| `string` | 文本输入框 | `required` 校验、`pattern` 正则校验 |
| `int`、`integer` | 文本输入框 | 校验整数及上下限，写入整数 |
| `number` | 文本输入框 | 校验有限数值及上下限，写入数值 |
| `bool`、`boolean` | 下拉选择框 | 选择 `true` 或 `false`，写入布尔值 |
| `password` | 密码输入框（隐藏输入） | `required` 校验、多条 `patterns` 正则校验 |
| `enum` | 下拉选择框 | 支持逗号分隔字符串和字符串数组 |
| `version` | 下拉选择框 / 文本输入框 | 选项来自包 metadata 的 `app.version` 列表；无列表时回退为文本输入 |
| `storageClass` | 下拉选择框 / 文本输入框 | 选项来自集群的 StorageClass 列表；无法获取时回退为文本输入 |

**FieldSchema 结构**：

| 字段 | 类型 | 说明 |
|------|------|------|
| `type` | string | 字段类型（必填，为空则跳过） |
| `label` | string | 人类可读的显示名称 |
| `required` | bool | 是否为必填项 |
| `default` | interface{} | 默认值 |
| `description` | string | 补充说明 |
| `placeholder` | string | 空输入框的提示文本 |
| `pattern` | string | 正则验证（string 类型使用） |
| `min` | 数值或数字字符串 | 数值字段的下界（含） |
| `max` | 数值或数字字符串 | 数值字段的上界（含） |
| `options` | 字符串或字符串数组 | 枚举选项，例如 `"ClusterIP,NodePort"` 或 `["ClusterIP","NodePort"]` |
| `patterns` | []PatternRule | 多条验证规则（password 类型使用） |

### 7.3 参数验证

- **必填校验**：`required=true` 的字段不允许空白输入。
- **正则校验**：`pattern` 或 `patterns` 中定义的正则表达式用于输入验证，不匹配时显示描述信息。
- **范围校验**：整数和数值均支持 `min` 和 `max`，包括值为零的边界。
- **枚举校验**：`enum` 类型仅允许从 `options` 中选择。

如果基线在 `spec.necessary.repository` 声明普通字符串，表单会将该值作为镜像仓库默认值。声明为空字符串时，需要输入部署环境可用的仓库前缀，例如 `registry.example.com/middleware`。

**值收集与嵌套**：

旧版表单中，用户输入的值按点分隔路径（如 `resource.postgresql.limits.cpu`）收集为扁平 map，然后通过 `BuildNecessaryValues()` 转换为嵌套结构：

```
{"resource.postgresql.limits.cpu": "1"}
  -->
{"resource": {"postgresql": {"limits": {"cpu": "1"}}}}
```

---

## 8. 输出格式

### 8.1 Table 格式

表格默认显示 MID 和 MO 的 `STATE`、`VERSION`、`UPGRADE` 等列。MO 的 `READY` 和 `RUNTIME` 只反映主 Deployment。用 `-o wide` 展开标签。状态列的含义见[如何判断实例升级结果](#如何判断实例升级结果)。

### 8.2 JSON 格式

`get middleware`、`get operator` 和 `get action` 按名称查询时返回单个对象，保留 API 服务器返回的扩展字段。`get all -o json` 返回一个 `apiVersion: v1`、`kind: List` 的对象。下面从 `.items[]` 逐项提取资源类型、命名空间和名称。

```bash
saola get all -n my-ns -o json |
  jq -r '.items[] | [.kind, .metadata.namespace, .metadata.name] | @tsv'
```

### 8.3 YAML 格式

用 `saola get operator my-redis-op -n my-ns -o yaml` 查看单个 MO 的完整状态。`get all -o yaml` 输出同样的 `List` 结构。`create -f` 每次只接受一个 MID 或 MO 清单。

### 8.4 Name 格式

`saola get all -n my-ns -o name` 每行输出一个 `type/name`，省略分组标题。跨命名空间查询如需区分同名对象，使用上面的 JSON 示例并将 `-n my-ns` 换成 `-A`。

---

## 9. 配置与环境

### 9.1 配置文件

saola-cli 当前不使用独立配置文件。所有配置通过命令行 flag 和环境变量传入。

`Config` 结构体包含以下字段：

| 字段 | 来源（优先级从高到低） | 默认值 |
|------|----------------------|--------|
| `Kubeconfig` | `--kubeconfig` -> `$KUBECONFIG` | 空（使用 `~/.kube/config`） |
| `Context` | `--context` | 空（使用 kubeconfig 默认 context） |
| `Namespace` | `--namespace` → 清单命名空间（仅 `create -f`）→ `SAOLA_NAMESPACE` | 按名称操作 MO 需要显式指定，详见 [2.2 命名空间选项](#22-命名空间选项) |
| `PkgNamespace` | `--pkg-namespace` -> `$SAOLA_PKG_NAMESPACE` | `middleware-operator` |
| `LogLevel` | `--log-level` | `info` |
| `NoColor` | `--no-color` | `false` |

### 9.2 环境变量

参见 [2.5 环境变量](#25-环境变量)。

---

## 10. 与其他项目的数据流

### 10.1 saola-cli --> dataservice-baseline（消费包）

saola-cli 的 `build` / `install` 命令将 dataservice-baseline 项目构建产出的本地目录打包为 TAR 归档。包目录中包含：

- `metadata.yaml`：包元数据
- `baselines/`：MiddlewareBaseline、MiddlewareOperatorBaseline、MiddlewareActionBaseline 的 YAML/JSON 定义
- `configurations/`：CUE/Go 配置模板
- `actions/`：Action 执行模板
- `crds/`：CRD 定义文件

### 10.2 saola-cli --> OpenSaola（创建 K8s 资源）

saola-cli 在 Kubernetes 集群中创建以下资源，由 OpenSaola 消费：

| 资源类型 | 创建方式 | OpenSaola 行为 |
|----------|----------|-------------------|
| Secret（包） | `saola install` / `saola upgrade` | 监听 `install` annotation，解压 TAR，加载 baseline/config/action 模板 |
| Middleware CR | `saola create` | Reconcile 循环：查找包 -> 渲染模板 -> 部署底层资源 -> 状态上报 |
| MiddlewareOperator CR | `saola create` | Reconcile 循环：部署 operator deployment -> 就绪检查 -> 状态上报 |
| MiddlewareAction CR | `saola run` | Reconcile 循环：执行一次性操作 -> 状态上报 |

### 10.3 完整数据流图

```text
包目录 ── saola build ──→ 本地 .pkg 归档
包目录 ── saola install / upgrade ──→ 包 Secret ──→ OpenSaola 启用包
实例清单 ── saola create ──→ MO / MID ──→ 控制器部署资源
saola upgrade operator / middleware ──→ 更新实例请求 ──→ Updating
saola run ──→ MiddlewareAction ──→ 操作结果
```

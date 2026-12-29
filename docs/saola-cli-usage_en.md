# Saola CLI Usage Guide

[中文](saola-cli-usage.md) | **English**

> This guide covers Saola CLI v1.3.0. Check the build with `saola version`. If automation relies on exit codes, start with [Check an instance upgrade](#check-an-instance-upgrade).

## Table of Contents

- [1. Overview](#1-overview)
  - [1.1 What is saola-cli](#11-what-is-saola-cli)
  - [1.2 Core Features](#12-core-features)
  - [1.3 Relationship with OpenSaola / dataservice-baseline](#13-relationship-with-opensaola--dataservice-baseline)
  - [1.4 Installation and Build](#14-installation-and-build)
- [2. Global Configuration](#2-global-configuration)
  - [2.1 Kubeconfig Configuration](#21-kubeconfig-configuration)
  - [2.2 Namespace Options](#22-namespace-options)
  - [2.3 Output Format (-o flag)](#23-output-format--o-flag)
  - [2.4 Other Global Flags](#24-other-global-flags)
  - [2.5 Environment Variables](#25-environment-variables)
- [3. Command Reference](#3-command-reference)
  - [3.1 Package Management (saola pkg)](#31-package-management-saola-pkg)
  - [3.2 Middleware Instance Management](#32-middleware-instance-management)
    - [Check an instance upgrade](#check-an-instance-upgrade)
  - [3.3 Operator Management](#33-operator-management)
  - [3.4 Baseline Management](#34-baseline-management)
  - [3.5 Action Management](#35-action-management)
  - [3.6 Top-level Commands](#36-top-level-commands)
  - [3.7 Package Image Export and Import](#37-package-image-export-and-import)
  - [3.8 Local Package Validation](#38-local-package-validation)
  - [3.9 Help and Shell Completion](#39-help-and-shell-completion)
- [4. Package Specification](#4-package-specification)
  - [4.1 TAR Package Format and Directory Structure](#41-tar-package-format-and-directory-structure)
  - [4.2 metadata.yaml Requirements](#42-metadatayaml-requirements)
  - [4.3 Package State Machine](#43-package-state-machine)
- [5. Secret Structure](#5-secret-structure)
  - [5.1 Secret Generated After Package Installation](#51-secret-generated-after-package-installation)
  - [5.2 Secret Labels and Annotations](#52-secret-labels-and-annotations)
  - [5.3 Secret data Fields](#53-secret-data-fields)
- [6. Complete Workflow Examples](#6-complete-workflow-examples)
  - [6.1 Complete Flow from Scratch](#61-complete-flow-from-scratch)
  - [6.2 Package Lifecycle](#62-package-lifecycle)
  - [6.3 Upgrade the MO then the MID](#63-upgrade-the-mo-then-the-mid)
  - [6.4 Clean up test instances](#64-clean-up-test-instances)
  - [6.5 Offline Package and Image Delivery](#65-offline-package-and-image-delivery)
- [7. Interactive Creation Details](#7-interactive-creation-details)
  - [7.1 Interactive Flow](#71-interactive-flow)
  - [7.2 JSON Schema Support](#72-json-schema-support)
  - [7.3 Parameter Validation](#73-parameter-validation)
- [8. Output Formats](#8-output-formats)
  - [8.1 Table Format](#81-table-format)
  - [8.2 JSON Format](#82-json-format)
  - [8.3 YAML Format](#83-yaml-format)
  - [8.4 Name Format](#84-name-format)
- [9. Configuration and Environment](#9-configuration-and-environment)
  - [9.1 Configuration File](#91-configuration-file)
  - [9.2 Environment Variables](#92-environment-variables)
- [10. Data Flow with Other Projects](#10-data-flow-with-other-projects)
  - [10.1 saola-cli --> dataservice-baseline (Consuming Packages)](#101-saola-cli----dataservice-baseline-consuming-packages)
  - [10.2 saola-cli --> OpenSaola (Creating K8s Resources)](#102-saola-cli----opensaola-creating-k8s-resources)
  - [10.3 Complete Data Flow Diagram](#103-complete-data-flow-diagram)

---

## 1. Overview

### 1.1 What is saola-cli

saola-cli is the CLI companion tool for OpenSaola, used to manage middleware packages (Package), Middleware and MiddlewareOperator custom resources, trigger Action operations, and query Baseline templates in Kubernetes clusters.

Project name: `saola-cli`, compiled binary name: `saola`.

### 1.2 Core Features

- **Package Management**: Build local directories into zstd-compressed TAR archives, install/uninstall/upgrade/list/inspect installed middleware packages.
- **Middleware Instance Management**: Create, list, describe, upgrade, and delete Middleware custom resources.
- **MiddlewareOperator Management**: Create, list, describe, upgrade, and delete MiddlewareOperator custom resources.
- **Baseline Queries**: List and view MiddlewareBaseline / MiddlewareOperatorBaseline / MiddlewareActionBaseline embedded in installed packages.
- **Action Management**: Trigger one-off operations (MiddlewareAction), query and describe their execution status.
- **Interactive Creation**: Terminal-guided forms (based on charmbracelet/huh) for selecting baselines, filling parameters, previewing YAML, and confirming creation.
- **Bilingual Support**: Switch between Chinese (default) and English via `--lang`.
- **kubectl-style Shortcut Commands**: `saola get`, `saola create`, `saola delete`, `saola describe`, `saola run`, etc.
- **Separate disable and uninstall semantics**: `saola disable package <name>` only disables a package; `saola uninstall <name>` cleans package resources and deletes the package Secret.

### 1.3 Relationship with OpenSaola / dataservice-baseline

| Project | Responsibility | Relationship with saola-cli |
|---------|---------------|-----------------------------|
| **OpenSaola** | Kubernetes Operator that watches CRD changes and reconciles middleware lifecycle | Secrets / CRs created by saola-cli are consumed and processed by OpenSaola |
| **dataservice-baseline** | Provides 40+ middleware CUE/Go templates, Baseline definitions, and Action templates | Package directory contents packaged by saola-cli originate from dataservice-baseline build artifacts |

`saola build` produces a local archive. `saola install` or `saola upgrade <directory>` publishes the package to the cluster. `saola create` creates instances that OpenSaola reconciles using package definitions.

### 1.4 Installation and Build

```bash
# Build from source
cd saola-cli
make build

# Binary is at bin/saola
./bin/saola version
```

Version information is injected via `-ldflags` during build:

| Variable | Description |
|----------|-------------|
| `Version` | Exact tag for official releases; local Makefile builds use git describe, falling back to `dev` |
| `GitCommit` | Full Git commit hash, falling back to `unknown` |
| `BuildDate` | Source commit time converted to UTC, falling back to `unknown` |

---

## 2. Global Configuration

### 2.1 Kubeconfig Configuration

saola uses standard kubeconfig loading rules:

1. `--kubeconfig` flag to explicitly specify the path
2. `$KUBECONFIG` environment variable (a list of files separated by the OS path list separator)
3. `~/.kube/config` default path

Use `--context` to specify the kubeconfig context to use.

### 2.2 Namespace Options

| Operation | Namespace precedence |
|---|---|
| MID and Action commands, MO lists, `get all` | `-n` → `SAOLA_NAMESPACE` → selected context namespace → `default`. Use `-A` for lists that support all namespaces. |
| Get, describe, upgrade or delete an MO by name | `-n` → `SAOLA_NAMESPACE`. Omitting both is an error. |
| `create -f` | `-n` → manifest `metadata.namespace` → `SAOLA_NAMESPACE`. MID can also fall back to the context and `default`. MO requires an explicit namespace. |
| Package Secrets | `--pkg-namespace` → `SAOLA_PKG_NAMESPACE` → `middleware-operator`. Match the OpenSaola data namespace. |

For an instance in `my-ns` and packages in `packages`, run `saola create -f middleware.yaml -n my-ns --pkg-namespace packages`.

### 2.3 Output Format (-o flag)

Common `-o` / `--output` formats are listed below. Check the subcommand’s `--help` for supported formats.

| Format | Description |
|--------|-------------|
| `table` | Default, aligned table output |
| `wide` | Extended table. MID and MO include an extra LABELS column. |
| `yaml` | Full YAML format output |
| `json` | Indented JSON format output |
| `name` | Only outputs `type/name`, similar to `kubectl get -o name` |

### 2.4 Other Global Flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--lang` | string | `zh` | Display language: `zh` (Chinese) or `en` (English) |
| `--log-level` | string | `info` | Log level: `debug`, `info`, `warn`, `error` |
| `--no-color` | bool | `false` | Disable colored output |
| `-h`, `--help` | bool | `false` | Show help information |

### 2.5 Environment Variables

| Environment Variable | Corresponding Flag | Description |
|---------------------|-------------------|-------------|
| `KUBECONFIG` | `--kubeconfig` | kubeconfig file path |
| `SAOLA_NAMESPACE` | `--namespace` | Default resource namespace |
| `SAOLA_PKG_NAMESPACE` | `--pkg-namespace` | Default package Secret namespace |

> Note: CLI flags take precedence over environment variables. Environment variables only take effect when the corresponding flag is not explicitly set.

---

## 3. Command Reference

### 3.1 Package Management (saola pkg)

Package management commands are accessed via `saola package` (alias `saola pkg`), and can also be used through top-level shortcut commands.

---

#### saola pkg build

**Syntax**: `saola package build <pkg-dir> [flags]`

**Description**: Build a local directory into a zstd-compressed TAR file without installing. Suitable for CI pipelines or offline distribution scenarios.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<pkg-dir>` | - | positional | required | Local package directory path |
| `--output` | `-o` | string | `<name>-<version>.pkg` | Output file path |

**Examples**:
```bash
# Build current directory
saola package build .

# Specify output path
saola package build ./my-redis --output ./dist/redis-v1.pkg
```

**Notes**:
- The package directory must contain a `metadata.yaml` file with `name` and `version` as required fields.
- The output directory is created automatically if it does not exist.
- Hidden files and directories (starting with `.`) are automatically skipped.

---

#### saola pkg install

**Syntax**: `saola package install <pkg-dir> [flags]`

**Description**: Build a local package directory and create an Immutable Secret in the `pkg-namespace`. OpenSaola will automatically install the package upon detecting the Secret.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<pkg-dir>` | - | positional | required | Local package directory path |
| `--name` | - | string | `<name>-<version>` | Override Secret name |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for installation to complete (e.g., `5m`) |
| `--dry-run` | - | bool | `false` | Pack and print the target Secret name without creating it or emitting full YAML |

**Examples**:
```bash
# Install from current directory
saola package install .

# Specify name and wait
saola package install ./my-redis --name redis-v1 --wait 5m

# Preview only
saola package install . --dry-run
```

**Notes**:
- If a Secret with the same name already exists, the command will error and suggest using `package upgrade`.
- In the namespace selected by `--pkg-namespace`, the publishing account needs `get`, `list`, `create`, and `patch` on Secrets. The CLI lists Secret metadata by component and version. During a concurrent publication conflict, it needs `delete` to remove its unpublished Secret.
- Each component version has one Secret name. Choose an optional `--name` on first publication and reuse it for that version. After an interrupted publication, run `saola package upgrade <pkg-dir> --wait 5m` with the original directory and the same `--name` if one was specified.
- `--wait` waits for `middleware.cn/enabled=true` and reports installation errors. Upgrade existing MID and MO instances separately after activation.
- On installation failure, the `installError` annotation on the Secret will contain the error message.

---

#### saola pkg disable

**Syntax**: `saola package disable <name>`

**Description**: Mark the package Secret as `enabled=false` without deleting the Secret or cleaning published Baseline / Configuration / Action resources.

**Examples**:
```bash
saola package disable redis-v1
saola disable package redis-v1
```

**Notes**:
- Disable is a reversible state change and is not the same as uninstall.
- If the package has a pending install/uninstall annotation, the command fails; wait for the current operation to complete before disabling.

---

#### saola pkg uninstall

**Syntax**: `saola package uninstall <name> [flags]`

**Description**: Request a real package uninstall. The CLI first checks whether any Middleware or MiddlewareOperator still references the package. If so, it fails and tells the user to delete those resources first. Once the check passes, the CLI adds the `middleware.cn/package-secret-cleanup` finalizer to the package Secret and sends a delete request; OpenSaola cleans package-published resources while the Secret is Terminating, then removes the finalizer so Kubernetes deletes the package Secret.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Package Secret name |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for uninstallation to complete |

**Examples**:
```bash
saola package uninstall redis-v1
saola package uninstall redis-v1 --wait 5m
```

**Notes**:
- Check that no MID or MO still references this package. Keep the source archive until all references have moved and rollback no longer needs it.
- `--wait` completes only when the package Secret is deleted (NotFound).
- If OpenSaola's second check finds that the package is still in use, it writes `middleware.cn/uninstallError` to the Secret and keeps the finalizer; after the references are deleted, a later operator retry continues cleanup.

---

#### saola pkg upgrade

**Syntax**: `saola package upgrade <pkg-dir> [flags]`

**Description**: Create a versioned Secret and let the operator activate the target package. Repeating an upgrade with identical files reuses the Secret and requests activation if it is disabled.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<pkg-dir>` | - | positional | required | Local package directory path |
| `--name` | - | string | `<name>-<version>` | Override Secret name |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for installation to complete after upgrade |

**Examples**:
```bash
# Publish under the default name or resume waiting with the same contents
saola package upgrade ./my-redis --wait 5m

# If this version was originally named redis-custom, use this command instead
saola package upgrade ./my-redis --name redis-custom --wait 5m
```

**Notes**:
- The CLI creates a missing target Secret. For an active or installing package, reuse the original name and contents to continue waiting.
- Installation and upgrade use the same per-version name, permissions, and recovery procedure described in the install section above.
- If a Secret name already holds different contents, the upgrade fails and preserves the original package. Bump `version` in `metadata.yaml` and use the default name, or choose a new `--name` for the new version.
- The CLI refuses to reuse a target with `middleware.cn/installError`, a pending deletion or an identity mismatch. Publish corrected contents under a new version. **v1.1.0 deletes and recreates an existing target Secret.** Check its name first to protect existing archives.

---

#### saola pkg inspect

**Syntax**: `saola package inspect <name> [flags]`

**Description**: Read the specified package's Secret from `pkg-namespace`, decompress the TAR archive, and display the file list and metadata.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Package Secret name |
| `--output` | `-o` | string | `table` | Output format: `table`, `yaml`, `json` |

**Examples**:
```bash
saola package inspect redis-v1
saola package inspect redis-v1 -o yaml
```

**Notes**:
- `table` format outputs metadata fields and file list (with file sizes).
- `yaml` / `json` format outputs the complete package data structure.

---

#### saola pkg list

**Syntax**: `saola package list [flags]` (alias: `saola package ls`)

**Description**: List all installed middleware package Secrets in `pkg-namespace`.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--component` | - | string | empty | Filter by component name |
| `--version` | - | string | empty | Filter by package version |
| `--output` | `-o` | string | `table` | Output format: `table`, `yaml`, `json` |

**Examples**:
```bash
saola package list
saola package list --component redis
saola package list -o yaml
```

**Notes**:
- Table output columns: `NAME`, `COMPONENT`, `VERSION`, `ENABLED`, `CREATED`.
- Package queries accept Secrets labeled `middleware.cn/project=opensaola` or `middleware.cn/project=zeus-operator`. Looking up a Secret with another project label returns an error.
- When no packages are found, outputs "No packages found."

---

### 3.2 Middleware Instance Management

Use `saola get middleware`, `saola describe middleware`, `saola upgrade middleware`, and `saola delete middleware`; the resource aliases are `mw` and `mid`. Create resources with `saola create -f <file>`.

#### Check an instance upgrade

Read `UPGRADE` first, then compare `VERSION` and `BASELINE` with your target. `STATE` reports the current reconciliation state. These three snapshots of one instance omit namespace, baseline and age.

```text
NAME       STATE         VERSION   UPGRADE
my-redis   Available     1.0.0     Failed
my-redis   Unavailable   2.0.0     Retrying
my-redis   Available     2.0.0     Succeeded
```

The first attempt targeted `1.1.0`. Installation was rejected while the old instance remained available. The next attempt selected `2.0.0` but a resource write failed. The original request completed after the problem was resolved.

| `UPGRADE` | How the CLI decides | Next step |
|---|---|---|
| `InProgress` | A `middleware.cn/update` request exists, publication is in progress, or `Updating=Unknown` | Wait. A new request takes precedence over a retained result. |
| `Conflict` | The controller reported a field conflict for this generation | Run `saola resolve` to review it. Waiting cannot approve a deletion. |
| `Resolving` | A decision is pending verification | Wait for the result. Review any new conflict separately. |
| `Retrying` | After the switch, `middleware.cn/pending-upgrade` remains and `Updating=False` for the current generation | Investigate `message` and keep the publication record intact. |
| `Failed` | No pending markers and the latest `Updating=False` | Check which target failed and why. Fix the cause before resubmitting. |
| `Succeeded` | No pending markers and the latest `Updating=True` | Verify the target baseline, workload and original data. |
| `-` | No pending markers or `Updating` condition | Older controllers may omit the outcome. Check the actual target. |

Read the failed target version and cause with the commands below. For an MO, replace `middleware my-redis` with `operator my-redis-op`.

```bash
saola get middleware my-redis -n my-ns
saola get middleware my-redis -n my-ns -o json |
  jq -r '.status.conditions[]? | select(.type=="Updating") | [.status, .reason, .message] | @tsv'
```

**Waiting in scripts.** Without `--wait`, or with `--wait 0`, exit 0 confirms submission or reuse only. Supply a duration such as `--wait 5m` to track publication.

- The CLI follows the original UID and waits for both `middleware.cn/update` and `middleware.cn/pending-upgrade` to clear. Success requires the requested package version and baseline, `status.observedGeneration` equal to `metadata.generation` and `status.state=Available`. Replacement, deletion, rejection and timeout return a nonzero exit code.
- Repeat the command with the same version and baseline to resume waiting for an outstanding request. A timeout ends only the client wait. The CLI reports observed failures while publication retries. Once the request has ended, running the command again can start another publication.
- A different target is rejected while a request is queued. With only a pending publication record, the CLI warns and submits the new target. Use `get` for inspection to avoid changing targets.

**Compatibility.** OpenSaola v1.6.0 may omit upgrade results. Saola CLI v1.3.0 still checks the actual version, baseline and current-generation state. saola-cli v1.1.0 lacks the `UPGRADE` column and can report success while the old version is `Available`. Update the CLI first for automation that relies on exit codes.

---

#### saola resolve middleware / operator

The controller preserves independent live settings automatically when it can still apply the requested changes. A conflict can occur during an upgrade or an ordinary edit. When a review is needed, `upgrade --wait` exits early with a nonzero status and prints the command to inspect the conflict.

These commands read the affected resource, configuration source and field location from status. They do not submit a decision.

```bash
saola --lang en resolve middleware my-redis -n my-ns
saola --lang en resolve operator my-redis-op -n my-ns
saola resolve middleware my-redis -n my-ns -o json
```

Use one of the choices offered by the preview. Replace `$ID` with the current review ID.

- To keep the live field, run `saola resolve middleware my-redis -n my-ns --id "$ID" --keep-live --wait 2m`. This preserves the field for this withdrawal. Declare it in the instance or package if you want to manage it permanently.
- If you have verified that the listed field should be removed, run `saola resolve middleware my-redis -n my-ns --id "$ID" --use-desired --wait 2m`.
- If there are no choices, inspect the live resource and the source configuration. Declare the settings to keep and publish normally. Do not delete instances or history Secrets or relax ownership checks.

Previews hide business values. An ID covers a single conflict. Review again when the instance, target or live configuration changes. A timeout does not cancel a submitted choice. A preview showing no conflict or JSON `null` only means that no current review is reported. Check the observed generation, publication result, running images, mounts and application data separately.

Use a controller supporting `FieldConflict` and a CLI that includes `resolve`. CLI v1.3.0 has no resolve command. Older clients can submit a revised declaration that explicitly retains the required fields.

---

#### saola create — Middleware

**Syntax**: `saola create -f <file> [flags]`

**Description**: Read a Middleware manifest from the specified YAML file and create it in the cluster. The command automatically finds the matching MiddlewareBaseline from installed packages based on `spec.baseline`, and populates the following labels and `spec.operatorBaseline`:

- `middleware.cn/packagename`
- `middleware.cn/packageversion`
- `middleware.cn/component`
- `middleware.cn/definition`

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--file` | `-f` | string | required | YAML manifest file path |
| `--namespace` | `-n` | string | empty (uses value from manifest) | Override namespace in manifest |

**Examples**:
```bash
saola create -f middleware.yaml
saola create -f middleware.yaml -n production
```

**Notes**:
- `spec.baseline` is a required field, used to locate the matching package and baseline.
- If no matching MiddlewareBaseline is found in installed packages, the command will error.
- Automatic completion fills `spec.operatorBaseline.name` and `spec.operatorBaseline.gvkName` independently. With only `gvkName: secondary` in the file, the CLI fills the baseline name and preserves `secondary`.
- After creation the CLI matches the MID’s `spec.operatorBaseline.name` to an MO’s `spec.baseline` in the same namespace. This is a baseline name. A missing match produces a warning.
- Middleware does not automatically create a MiddlewareOperator; it must be created independently.

---

#### saola get middleware

**Syntax**: `saola get middleware [name] [flags]`

**Description**: List all Middleware resources in a namespace, or get a single resource by name.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `[name]` | - | positional | optional | If specified, get a single resource |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--all-namespaces` | `-A` | bool | `false` | List across all namespaces |
| `--output` | `-o` | string | `table` | Output format: `table`, `wide`, `yaml`, `json`, `name` |

**Examples**:
```bash
saola get middleware
saola get middleware my-redis
saola get middleware my-redis -o yaml
saola get middleware -A -o json
```

**Notes**:
- Table output columns: `NAME`, `NAMESPACE`, `BASELINE`, `STATE`, `VERSION`, `UPGRADE`, `AGE`.
- `VERSION` is the selected package version. `STATE` and `UPGRADE` report reconciliation and upgrade outcomes separately. See [Check an instance upgrade](#check-an-instance-upgrade).
- For details, run `saola get middleware <name> -n <ns> -o yaml` and read `message` on the `Updating` entry in `status.conditions`.
- `wide` format additionally shows the `LABELS` column.
- `name` format outputs `middleware/<name>`.

---

#### saola describe middleware

**Syntax**: `saola describe middleware <name> [flags]`

**Description**: Get a single Middleware resource and output its spec, status, and conditions in a human-readable format.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Middleware resource name |
| `--namespace` | `-n` | string | empty | Target namespace |

**Examples**:
```bash
saola describe middleware my-redis
saola describe middleware my-redis -n production
```

**Output content**:
- Metadata: Name, Namespace, Age, Labels, Annotations
- Spec: Baseline, OperatorBaseline (Name/GvkName), Configurations, PreActions
- Status: State, Reason, ObservedGeneration, CustomResources (Type/Phase/Replicas/Reason)
- Conditions: TYPE, STATUS, REASON, MESSAGE

---

#### saola upgrade middleware

**Syntax**: `saola upgrade middleware <name> [flags]`

**Description**: Trigger OpenSaola to perform a version upgrade by setting `middleware.cn/update` and `middleware.cn/baseline` annotations on the Middleware CR.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Middleware instance name |
| `--to-version` | - | string | required | Nonempty `version` from the target package’s `metadata.yaml` |
| `--baseline` | - | string | empty (keep current value) | Target baseline name |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for upgrade to complete |

**Examples**:
```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0
saola upgrade mw my-redis -n my-ns --to-version 2.0.0 --wait 5m
```

**Notes**:
- The second command joins the first request if it is still in progress. If it has finished, the second command can trigger another publication. For routine use, run just the command with `--wait`.
- The switch writes only `spec.baseline` in the MID spec. Omitting `--baseline` keeps the current baseline name. The instance retains explicit `necessary`, `parameters`, `operatorBaseline`, `preActions` and `configurations`. The package upgrade leaves `spec.necessary.version` intact. Defaults and rendering in the target baseline can still change the actual resources.
- For waits, failures and compatibility, see [Check an instance upgrade](#check-an-instance-upgrade).

---

#### saola delete middleware

**Syntax**: `saola delete middleware <name> [flags]`

**Description**: Delete a Middleware resource by name. Silently skips if the resource does not exist.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Middleware resource name |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for deletion to complete (polls every 2 seconds) |

**Examples**:
```bash
saola delete middleware my-redis
saola delete middleware my-redis -n production
saola delete middleware my-redis --wait 2m
```

---

### 3.3 Operator Management

Use `saola get operator`, `saola describe operator`, `saola upgrade operator`, and `saola delete operator`; the resource alias is `op`. Create resources with `saola create -f <file>`.

---

#### saola create — MiddlewareOperator

**Syntax**: `saola create -f <file> [flags]`

**Description**: Read a MiddlewareOperator manifest from a YAML file and create it in the cluster. The command automatically finds the matching MiddlewareOperatorBaseline from installed packages based on `spec.baseline`, and populates the four required labels.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--file` | `-f` | string | required | YAML manifest file path |
| `--namespace` | `-n` | string | empty | Override namespace in manifest |

**Examples**:
```bash
saola create -f operator.yaml
saola create -f operator.yaml --namespace my-ns
```

**Notes**:
- Checks for existing resource with the same name before creation; errors if it already exists.
- If no matching MiddlewareOperatorBaseline is found in installed packages, the command will error.
- `namespace` is required: must be provided via `--namespace`, the manifest's namespace, or global configuration.

---

#### saola get operator

**Syntax**: `saola get operator [name] [flags]`

**Description**: List or query MiddlewareOperator resources.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `[name]` | - | positional | optional | If specified, get a single resource |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--all-namespaces` | `-A` | bool | `false` | List across all namespaces |
| `--output` | `-o` | string | `table` | Output format: `table`, `wide`, `yaml`, `json`, `name` |

**Examples**:
```bash
saola get operator
saola get operator redis-operator -n my-ns
saola get operator -A -o yaml
```

**Notes**:
- Table output columns: `NAME`, `NAMESPACE`, `BASELINE`, `STATE`, `READY`, `RUNTIME`, `VERSION`, `UPGRADE`, `AGE`.
- `READY` and `RUNTIME` describe the primary MO Deployment. `VERSION` and `UPGRADE` describe package selection and publication. See [Check an instance upgrade](#check-an-instance-upgrade).
- For details, run `saola get operator <name> -n <ns> -o yaml` and read `message` on the `Updating` entry in `status.conditions`.
- `wide` format additionally shows the `LABELS` column.
- Namespace is required when querying a single resource.

---

#### saola describe operator

**Syntax**: `saola describe operator <name> [flags]`

**Description**: Print the complete spec, status, conditions, and Deployment status for each operator of a MiddlewareOperator.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | MiddlewareOperator resource name |
| `--namespace` | `-n` | string | empty (required) | Target namespace |

**Examples**:
```bash
saola describe operator redis-operator -n my-ns
```

**Output content**:
- Metadata: Name, Namespace, Labels, Annotations, Created
- Spec: Baseline, PermissionScope, Configurations, PreActions (including fixed/exposed properties)
- Status: State, Ready, Runtime, OperatorAvailable, Reason, ObservedGeneration
- Conditions: TYPE, STATUS, REASON, MESSAGE
- OperatorStatus: Replicas, Ready, Available, Updated, Conditions for each Deployment
- Finalizers

---

#### saola upgrade operator

**Syntax**: `saola upgrade operator <name> [flags]`

**Description**: Trigger controller upgrade by setting `middleware.cn/update` and `middleware.cn/baseline` annotations.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | MiddlewareOperator instance name |
| `--to-version` | - | string | required | Nonempty `version` from the target package’s `metadata.yaml` |
| `--baseline` | - | string | empty (keep current Baseline) | Target Baseline name |
| `--namespace` | `-n` | string | empty (required) | Target namespace |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for upgrade to complete |

Alias: `op`

**Examples**:
```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
```

**Notes**:
- `--baseline` selects the target Operator baseline. The MO carries over `globe` and `preActions` and clears instance overrides for `deployment`, `permissionScope`, `permissions` and `configurations`. Record required settings before upgrading, review the target baseline and reapply overrides as needed.
- Wait for the primary MO Deployment to become ready before upgrading the original MID. Both resources use the same wait and retry rules. See [Check an instance upgrade](#check-an-instance-upgrade).

---

#### saola delete operator

**Syntax**: `saola delete operator <name> [flags]`

**Description**: Delete a MiddlewareOperator by name.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | MiddlewareOperator resource name |
| `--namespace` | `-n` | string | empty (required) | Target namespace |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for deletion to complete (Finalizer cleanup may take time) |

**Examples**:
```bash
saola delete operator redis-operator --namespace my-ns
saola delete operator redis-operator -n my-ns --wait 2m
```

**Notes**:
- Silently skips if the resource does not exist.
- `--wait` polls every 2 seconds to check whether the object has been completely removed from the cluster.

---

### 3.4 Baseline Management

Query baselines with `saola get baseline [name] --package <package>`; the resource alias is `bl`.

Named lookup supports only `middleware` and `operator`; use `saola get baseline --package <package> --kind action` to list action baselines.

The CLI reads YAML documents under `baselines/` and `actions/` in path and document order, matching the requested kind in `middleware.cn/v1`. File and interactive creation use the contents and labels from one list of enabled package Secrets.

---

#### saola get baseline <name>

**Syntax**: `saola get baseline <name> [flags]`

**Description**: Get a single MiddlewareBaseline or MiddlewareOperatorBaseline by name from installed middleware packages.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | Baseline name |
| `--package` | - | string | required | Package name to query |
| `--kind` | - | string | `middleware` | Baseline type: `middleware`, `operator` |
| `--output` | `-o` | string | `table` | Output format: `table`, `yaml`, `json` |

**Examples**:
```bash
saola get baseline default --package redis-v1
saola get baseline default --package redis-v1 --kind operator -o yaml
```

---

#### saola get baseline (list)

**Syntax**: `saola get baseline [flags]` (alias: `saola get bl`)

**Description**: List all MiddlewareBaseline, MiddlewareOperatorBaseline, or MiddlewareActionBaseline in a specified installed package.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--package` | - | string | required | Package name to query |
| `--kind` | - | string | `middleware` | Baseline type: `middleware`, `operator`, `action` |
| `--output` | `-o` | string | `table` | Output format: `table`, `yaml`, `json` |

**Examples**:
```bash
saola get baseline --package redis-v1
saola get baseline --package redis-v1 --kind middleware
saola get baseline --package redis-v1 --kind operator
saola get baseline --package redis-v1 --kind action
```

**Notes**:
- Table output columns (middleware/operator): `NAME`, `OPERATOR`, `CONFIGURATIONS`, `PREACTIONS`.
- Table output columns (action): `NAME`.
- When no results are found, outputs "No xxx baselines found."

---

### 3.5 Action Management

Trigger operations with `saola run` and inspect results with `saola get action` or `saola describe action`; the resource alias is `act`.

---

#### saola get action

**Syntax**: `saola get action [name] [flags]`

**Description**: List all MiddlewareAction resources in a namespace, or get a single resource by name.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `[name]` | - | positional | optional | If specified, get a single resource |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--all-namespaces` | `-A` | bool | `false` | List across all namespaces |
| `--output` | `-o` | string | `table` | Output format: `table`, `yaml`, `json` |

**Examples**:
```bash
saola get action
saola get action my-action-1234567890
saola get action -A
saola get action my-action-1234567890 -o yaml
```

**Notes**:
- Table output columns: `NAME`, `MIDDLEWARE`, `BASELINE`, `STATE`, `AGE`.
- When using `-A`, an additional `NAMESPACE` column is shown.

---

#### saola describe action

**Syntax**: `saola describe action <name> [flags]`

**Description**: Get a MiddlewareAction by name and display its full status and event information in a human-readable format.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<name>` | - | positional | required | MiddlewareAction name |
| `--namespace` | `-n` | string | empty | Target namespace |

**Examples**:
```bash
saola describe action my-action-1234567890
saola describe action my-action-1234567890 -n my-namespace
```

**Output content**:
- Metadata: Name, Namespace, Created
- Spec: Middleware, Baseline, Necessary (formatted JSON)
- Status: State, Reason, ObservedGeneration
- Conditions: TYPE, STATUS, REASON, MESSAGE

---

#### saola run

**Syntax**: `saola run <baseline> --middleware <name> [flags]`

**Description**: Create a MiddlewareAction CR to trigger a one-off operation on a specified Middleware instance. The API server generates a unique Action name using the baseline name as its prefix.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--middleware` | - | string | required | Associated Middleware instance name |
| `<baseline>` | - | positional | required | MiddlewareActionBaseline name |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--params` | - | string array | empty | Operation parameters in `key=value` format, comma-separated or repeated |
| `--wait` | - | duration | `0` (no wait) | Timeout for waiting for the operation to complete |

**Examples**:
```bash
saola run redis-backup --middleware my-redis
saola run redis-restore --middleware my-redis --params src=backup-001 --wait 5m
```

**Notes**:
- `--params` accepts JSON objects and key-value pairs:
  - Multiple specifications: `--params key1=val1 --params key2=val2`
  - Comma-separated: `--params k1=v1,k2=v2`
  - Structured values: `--params 'resource={"redis":{"replicas":5}}'`
  - Full JSON, including typed scalars and commas in strings: `--params '{"dryRun":true,"note":"a,b"}'`
- Parameters are serialized as JSON into the `spec.necessary` field.
- The API server generates a distinct Action name for each run. `--wait` polls `status.state` using the name returned at creation. `Available` means success and `Unavailable` means failure. After a timeout, use `saola get action <generated-name> -n <namespace>`. Running `run` again creates another Action.

---

### 3.6 Top-level Commands

Top-level verb commands provide a kubectl-style entry point across resource types. Package operations also have `saola package` / `saola pkg` forms.

---

#### saola build

`saola build` is equivalent to `saola package build`.

**Syntax**: `saola build <pkg-dir> [--output/-o <path>]`

---

#### saola install

`saola install` is equivalent to `saola package install`.

**Syntax**: `saola install <pkg-dir> [--name <name>] [--wait <duration>] [--dry-run]`

---

#### saola disable

`saola disable package` is equivalent to `saola package disable`.

**Syntax**: `saola disable package <name>`

---

#### saola uninstall

`saola uninstall` is equivalent to `saola package uninstall`, and also supports `saola uninstall package <name>`.

**Syntax**: `saola uninstall <name> [--wait <duration>]` or `saola uninstall package <name> [--wait <duration>]`

---

#### saola upgrade

`saola upgrade` is a multi-purpose upgrade command supporting both package upgrades and instance upgrades:

- **Package upgrade**: `saola upgrade <pkg-dir> [--name <name>] [--wait <duration>]`
  - Equivalent to `saola package upgrade`
- **Instance upgrade**: Routed via subcommands
  - `saola upgrade middleware <name> --to-version <v> [--baseline <b>] [-n <ns>] [--wait <d>]`
  - `saola upgrade operator <name> --to-version <v> [--baseline <b>] [-n <ns>] [--wait <d>]`
  - Aliases: `mw`, `mid`, `op`

When the first argument is not a known subcommand (`middleware`/`mw`/`mid`/`operator`/`op`), it automatically takes the package upgrade path.

---

#### saola delete

`saola delete` routes to the deletion logic of each resource type via resource type subcommands.

**Syntax**: `saola delete <resource-type> <name> [flags]`

**Supported resource types**:

| Type | Alias | Description |
|------|-------|-------------|
| `middleware` | `mw`, `mid` | Delete Middleware resource |
| `operator` | `op` | Delete MiddlewareOperator resource |

**Additional Flags**:
- `--dry-run`: Only print resources to be deleted without actually executing
- `--namespace` / `-n`: Target namespace
- `--wait`: Timeout for waiting for deletion to complete

**Examples**:
```bash
saola delete middleware my-redis
saola delete mw my-redis -n production
saola delete operator redis-operator -n my-ns --wait 2m
saola delete middleware my-redis --dry-run
```

---

#### saola get

`saola get` is the unified resource query entry point, routing via resource type subcommands.

**Syntax**: `saola get <resource-type> [name] [flags]`

**Supported resource types**:

| Type | Alias | Description |
|------|-------|-------------|
| `middleware` | `mw`, `mid` | Middleware resources |
| `operator` | `op` | MiddlewareOperator resources |
| `action` | `act` | MiddlewareAction resources |
| `baseline` | `bl` | Baseline resources (requires `--package`) |
| `package` | `pkg` | Installed middleware packages |
| `all` | - | Aggregate output of middleware, operator, and action |

**Examples**:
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

**Notes**:
- `saola get package [name]` reads package Secret metadata only. Without a name, it lists packages with optional `--component` and `--version` filters. Use `saola inspect <name>` to inspect archived files.
- `saola get baseline [name]` fetches one baseline when named, or lists baselines in the package when omitted.
- `saola get all` groups tables by kind. `-o json` and `-o yaml` return one `v1/List`. `-o name` prints one resource per line without section headers.

---

#### saola describe

`saola describe` displays resource details via resource type subcommands.

**Syntax**: `saola describe <resource-type> <name> [flags]`

**Supported resource types**:

| Type | Alias |
|------|-------|
| `middleware` | `mw`, `mid` |
| `operator` | `op` |
| `action` | `act` |

**Examples**:
```bash
saola describe middleware my-redis
saola describe mw my-redis -n production
saola describe operator redis-operator -n my-ns
saola describe action my-action-1234567890
```

---

#### saola inspect

`saola inspect` is equivalent to `saola package inspect`.

**Syntax**: `saola inspect <name> [-o table|yaml|json]`

---

#### saola create (with Interactive Mode)

`saola create` supports two modes:

- **File mode**: `saola create -f <file> [-n <namespace>] [--dry-run]`
  - Automatically detects the `kind` field in YAML and routes to Middleware or MiddlewareOperator creation logic
  - Supported kinds: `Middleware`, `MiddlewareOperator`
- **Interactive mode**: `saola create` (without `-f`)
  - Enters the terminal-guided creation flow (see Chapter 7 for details)

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--file` | `-f` | string | empty | YAML file path; enters interactive mode when empty |
| `--namespace` | `-n` | string | empty | Override namespace in manifest |
| `--dry-run` | - | bool | `false` | Only print the resource to be created (file mode only) |

**Examples**:
```bash
# Interactive creation
saola create

# Create from file
saola create -f middleware.yaml
saola create -f operator.yaml -n production
saola create -f middleware.yaml --dry-run
```

Supply one resource per file. A file containing multiple resources separated by `---` fails before any resource is created. Empty and comment-only documents are allowed. This limit applies to `create -f`. A baseline file inside a package can contain multiple YAML documents.

`--dry-run` requires `-f`. The CLI validates the kind, API version and Kubernetes name locally, then prints the kind and name. Older manifests that omit `apiVersion` use `middleware.cn/v1`. Supply either `metadata.name` or `metadata.generateName`. With a generated name, the preview shows the prefix and actual creation prints the name assigned by the cluster. Server-side field validation and package or baseline matching take place during actual creation.

---

#### saola run

`saola run` triggers a one-off operation, with the baseline name passed as a positional argument.

**Syntax**: `saola run <baseline> --middleware <name> [flags]`

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `<baseline>` | - | positional | required | MiddlewareActionBaseline name |
| `--middleware` | - | string | required | Associated Middleware instance name |
| `--namespace` | `-n` | string | empty | Target namespace |
| `--params` | - | string array | empty | Operation parameters in `key=value` format |
| `--wait` | - | duration | `0` | Wait for operation to complete |

**Examples**:
```bash
saola run redis-backup --middleware my-redis
saola run redis-restore --middleware my-redis --params src=backup-001 --wait 5m
```

---

#### saola version

**Syntax**: `saola version [-o json|yaml]`

**Description**: Print saola-cli's version number, build time, and Git commit information.

**Arguments/Flags**:

| Name | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--output` | `-o` | string | empty (human-readable format) | Output format: `json`, `yaml` |

**Examples**:
```bash
saola version
saola version -o json
```

**Output example** (default format):
```
Version: v1.0.0
Git Commit: abc1234
Build Date: 2026-01-01T00:00:00Z
```

---

### 3.7 Package Image Export and Import

`saola images export <pkg-dir>` discovers image references in a local middleware package directory and exports an image archive. `saola images import <archive>` pushes archived images to a target registry. Neither command requires a Kubernetes connection. Archives produced by `saola build` do not include container images; prepare both the package and image archive for offline delivery.

#### Export and transfer to an offline registry

Install `skopeo` and use `skopeo login` for source registries that require authentication. Replace the example registry addresses below with your own:

```bash
skopeo login registry.example.com

# List discovered images and candidates without probing or downloading
saola images export ./redis -r registry.example.com/middleware --dry-run

# Try repositories in order; preserve multi-platform manifests by default
saola images export ./redis \
  -r registry.example.com/middleware \
  -r registry-backup.example.com/middleware \
  -o redis-images.tar
```

Transfer both `redis-images.tar` and `redis-images.tar.lock.json`. The lock file preserves image names for import. If renamed or stored separately, select the matching file with `--lock-file`. Import and dry-run both compare the image set against the archive index and report any differences before pushing.

On a machine that can reach the destination registry, install `skopeo`, copy both files, and run:

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

Images are pushed to `<repository>/<image-name>:<tag>`, for example `registry.internal.example.com/middleware/redis:7.2.4`. To load images into local Docker, use the Docker archive workflow below. Import does not update image settings in the middleware package; configure the destination repository for deployment separately.

#### Choose an archive format

| `--format` | Export dependency | Purpose and platform behavior |
|------------|-------------------|-------------------------------|
| `skopeo` (default) | skopeo | OCI archive for `saola images import`; defaults to `--platform all --multi-arch=true`, preserving multi-platform manifests |
| `docker` | Docker or nerdctl | Single-platform archive for `docker load` / `nerdctl load`; select `--platform` explicitly |
| `docker-multi` | skopeo | Root OCI archive requiring `linux/amd64,linux/arm64` by default; load with modern Docker using the containerd image store |

```bash
# Traditional Docker: export each platform separately
saola images export ./redis -r registry.example.com/middleware \
  --format docker --platform linux/amd64 -o redis-amd64.tar
docker load -i redis-amd64.tar

# Modern Docker: include both AMD64 and ARM64
saola images export ./redis -r registry.example.com/middleware \
  --format docker-multi --platforms linux/amd64,linux/arm64 \
  -o redis-multi.tar
docker load -i redis-multi.tar
```

`docker-multi` checks every image for all requested platforms and tries the next repository if a candidate lacks a platform. By default, unresolved platform requirements cause export to fail. The current `saola images import` does not accept `docker` or `docker-multi` archives; use the default `skopeo` format for offline registry delivery.

#### Export flags

| Flag | Default | Description |
|------|---------|-------------|
| `-r, --repository` | Required | Candidate repositories, repeated or comma-separated; probed in order |
| `-o, --output` | `<name>-<version>-images.tar` | Archive path, not a query output format |
| `--lock-file` | `<output>.lock.json` | Output lock file path |
| `--format` | `skopeo` | `skopeo`, `docker`, or `docker-multi` |
| `--platform` | `all` | Platform for `skopeo` / `docker`, such as `linux/amd64` |
| `--platforms` | `linux/amd64,linux/arm64` | Required platforms for `docker-multi` |
| `--multi-arch` | `true` | Preserve multi-platform manifests when exporting with skopeo |
| `--insecure` | `false` | Skip registry TLS verification; also requires skopeo with docker format |
| `--skip-missing` | `false` | Export only resolved images, potentially producing an incomplete archive; still fails if none resolve |
| `--dry-run` | `false` | List candidates without probing registries or writing archive/lock files |
| `--timeout` | `30s` | Timeout for each image probe |

Export uses the selected backend's login credentials and has no `--creds` flag. Log in with Docker or nerdctl when using that backend. `--insecure` does not bypass authentication.

#### Import flags

| Flag | Default | Description |
|------|---------|-------------|
| `-r, --repository` | Required | One destination repository path |
| `--lock-file` | `<archive>.lock.json` | Matching image lock file; missing files cause an error |
| `--creds` | Empty | Destination credentials as `user:password`; alternatively use `skopeo login` beforehand |
| `--platform` | `all` | Import platform, such as `linux/amd64` |
| `--multi-arch` | `true` | Preserve multi-platform manifests when pushing |
| `--insecure` | `false` | Skip destination registry TLS verification |
| `--dry-run` | `false` | Check the lock file against the archive index and list targets without pushing |

Import the `skopeo` archive together with its matching `.lock.json`. Before the first push the CLI compares the tags in `images/index.json` with the lock file. For missing or extra tags, use both files from the same export. A successful preview checks the index. Verify the actual images in the destination registry after import.

#### Image discovery coverage

Referenced configurations use the values supplied by each baseline. When a separate image name accompanies a repository prefix, the template selects the tag. Discovery filters out candidates with missing names or empty path segments. When a single platform is requested and the first repository lacks that architecture, the CLI tries later candidates.

Discovery renders package content using `metadata.app.version` and necessary parameter defaults. It cannot enumerate all non-default conditional branches and has no `--set` / `--values` options. For offline delivery, also inventory optional features, conditional branches, upgrade jobs, and CRD default images. Dry-run output is not a complete inventory for every deployment scenario.

---

### 3.8 Local Package Validation

`saola validate <pkg-dir>` (equivalent to `saola package validate`) checks `metadata.yaml`, YAML documents, OpenSaola CR structure, and rendered MiddlewareConfiguration templates without connecting to a cluster. The CLI renders parameters with each baseline’s sample form values before rendering its configuration references. Failure returns a nonzero exit code. Success reports file, document and configuration-template counts. The `deferred` field lists checks that need instance inputs or values supplied by a PreAction.

```bash
saola validate ./redis
saola package validate ./redis -o json
```

`-o, --output` accepts `table` (default summary), `yaml`, or `json`. `saola build` and `saola upgrade <pkg-dir>` validate the package before proceeding. Run validation explicitly before installation as well. Local validation does not replace deployment and middleware functional checks.

### 3.9 Help and Shell Completion

```bash
saola --help
saola help images export
saola --lang en images export --help

# Enable completion in the current Bash session
source <(saola completion bash)

# Enable completion in the current Zsh session
# Initialize Zsh completion first if needed
autoload -Uz compinit && compinit
source <(saola completion zsh)
```

`saola completion fish` and `saola completion powershell` are also available. Run `saola completion <shell> --help` for persistent installation instructions. Use the installed binary's `--help` as the reference for available commands and flags.

---

## 4. Package Specification

### 4.1 TAR Package Format and Directory Structure

saola-cli builds local directories into zstd-compressed TAR archives. The root directory prefix inside the TAR is `<name>-<version>/`, allowing OpenSaola's `ReadTarInfo` to correctly strip the first-level path.

**Expected directory structure**:

```
<pkg-dir>/
  metadata.yaml          # Package metadata (required)
  baselines/             # Middleware/Operator/Action Baseline definitions
  configurations/        # Configuration templates
  actions/               # Action templates
  crds/                  # CRD definitions
  manifests/             # Platform frontend configuration files
```

The `manifests/` directory contains configuration files used by the platform frontend (e.g., parameter form definitions `parameters.yaml`, internationalization `i18n.yaml`, version rules `middlewareversionrule.yaml`, hidden menus `hiddenmenus.yaml`). This directory's contents are not directly processed by OpenSaola but consumed by platform frontend components.

**Packaging rules**:
- Hidden files and directories (starting with `.`, e.g., `.git`, `.DS_Store`) are automatically skipped.
- Only regular files are packaged; directories themselves are not stored in the TAR.
- Path separators are normalized to `/` (cross-platform compatibility).
- Uses `packages.Compress()` for zstd compression.

### 4.2 metadata.yaml Requirements

```yaml
name: redis                      # Required: package name
version: "1.0.0"                 # Required: package version
app:
  version: ["7.2.0", "7.2.1"]   # Supported application version list
  deprecatedVersion: []          # Deprecated version list
owner: "team-a"                  # Package owner
type: "cache"                    # Package type (valid values: db / mq / cache / search / storage)
description: "Redis package"     # Package description
```

**Required fields**: `name`, `version`. `PackDir()` returns an error if they are missing.

### 4.3 Package State Machine

Packages manage state through Labels and Annotations on the Secret:

| Stage | Observation | What to do |
|---|---|---|
| Staging | The immutable Secret has `middleware.cn/project=saola-cli-staging` and no install request yet. | The CLI checks for conflicting names for the component and version. After interruption, run `saola upgrade <directory>` with the original name and contents. |
| Activation | The CLI changes the project label to `opensaola` and sets `middleware.cn/install=true`. | The controller sets `middleware.cn/enabled=true` after installation. Read `middleware.cn/installError` if rejected. |
| Switch | The new package is enabled and the previous package is disabled. Both archives remain. | Upgrade MO and MID separately. Existing instances can still reference a disabled package. |
| Uninstall | The CLI checks instance references, adds a cleanup finalizer and requests Secret deletion. | The controller checks references again and releases the finalizer after cleanup. Check `middleware.cn/uninstallError` for remaining references. |

---

## 5. Secret Structure

### 5.1 Secret Generated After Package Installation

This example shows the Secret when the CLI submits the install request after staging. On success, the controller updates the enabled label and clears the request.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: <name>-<version>         # Default, can be overridden with --name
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

### 5.2 Secret Labels and Annotations

**Labels**:

| Label Key | Value | Description |
|-----------|-------|-------------|
| `middleware.cn/project` | `opensaola` | New packages use this label. Queries also recognize `zeus-operator`. |
| `middleware.cn/component` | `<metadata.name>` | Middleware component name (e.g., `redis`) |
| `middleware.cn/packageversion` | `<metadata.version>` | Package version number |
| `middleware.cn/packagename` | `<secret-name>` | Package Secret name |
| `middleware.cn/enabled` | `"true"` / `"false"` | Whether the package has been successfully installed and enabled |

**Annotations**:

| Annotation Key | Value | Description |
|----------------|-------|-------------|
| `middleware.cn/install` | `"true"` | Triggers installation |
| `middleware.cn/uninstall` | `"true"` | Triggers the compatible soft-uninstall path |
| `middleware.cn/installError` | error message | Set by operator on installation failure |
| `middleware.cn/uninstallError` | error message | Set by operator on uninstallation failure |

**Finalizers**:

| Finalizer | Description |
|-----------|-------------|
| `middleware.cn/package-secret-cleanup` | Protects package Secret deletion; OpenSaola removes it after cleaning package resources and deleting the MiddlewarePackage |

### 5.3 Secret data Fields

| Key | Description |
|-----|-------------|
| `package` (`packages.Release` constant, value is `"package"`) | zstd-compressed TAR archive byte content |

`immutable: true` protects the published archive. Each new version uses a separate package Secret. Identical content under the same name can reuse the existing Secret.

---

## 6. Complete Workflow Examples

### 6.1 Complete Flow from Scratch

Use a test cluster with OpenSaola installed. Prepare the `my-ns` namespace and both instance manifests. In the example package’s `metadata.yaml`, `name` is `redis` and `version` changes from `1.0.0` to `2.0.0`. Substitute your package versions and resource names.

```bash
saola validate ./my-redis-pkg
saola install ./my-redis-pkg --wait 5m
saola get baseline --package redis-1.0.0
saola get baseline --package redis-1.0.0 --kind operator
```

For an Operator-managed instance, create the MO first and check that its primary Deployment is ready. The MID’s `spec.operatorBaseline.name` must match the MO’s `spec.baseline`. Skip the MO steps for instances that do not use an Operator.

```bash
saola create -f operator.yaml -n my-ns
saola get operator my-redis-op -n my-ns
```

Create the MID, verify reads and writes, and record a value to read back after the upgrade.

```bash
saola create -f middleware.yaml -n my-ns
saola get all -n my-ns
saola describe middleware my-redis -n my-ns
```

### 6.2 Package Lifecycle

Check and publish the target package. The package command waits for activation. Keep the old package while instances may still use `1.0.0`.

```bash
saola validate ./redis-pkg-v2
saola upgrade ./redis-pkg-v2 --wait 5m
saola get package redis-2.0.0
saola get baseline --package redis-2.0.0 --kind operator
saola get baseline --package redis-2.0.0
```

### 6.3 Upgrade the MO then the MID

This example keeps both baseline names. If a baseline was renamed, check compatibility and specify its new name with `--baseline`. Verify that the new Operator supports existing instances before upgrading the MO.

```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
saola get operator my-redis-op -n my-ns
```

Once the MO upgrade succeeds and the primary Deployment is ready, upgrade the MID.

```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0 --wait 5m
saola get middleware my-redis -n my-ns
```

See [Check an instance upgrade](#check-an-instance-upgrade) to verify `UPGRADE`, `VERSION` and `BASELINE`. Check workloads and service endpoints, then read back the value recorded before the upgrade. If the upgrade fails, inspect `Updating.message` and retain the source archive.

### 6.4 Clean up test instances

**Only run cleanup when testing is over and you can discard the data.** Delete the test MID first.

```bash
saola delete middleware my-redis -n my-ns --wait 2m
```

Confirm that the managed resources are gone and no other instance needs this Operator before deleting the test MO.

```bash
saola delete operator my-redis-op -n my-ns --wait 2m
```

Before uninstalling a package, check references across namespaces with `saola get middleware -A` and `saola get operator -A`. Only run `saola uninstall redis-1.0.0 --wait 5m` once no instance or rollback needs the old package.

### 6.5 Offline Package and Image Delivery

This example transfers the local `./redis-pkg` directory and its images into an offline environment. Replace the source `registry.example.com/middleware` and destination `registry.internal.example.com/middleware` with your addresses. The source machine must be able to pull the images. The destination machine needs access to its internal registry and a Kubernetes cluster with OpenSaola installed. Install saola and skopeo on both machines.

**Step 1: validate and export in the source environment.**

```bash
saola validate ./redis-pkg
skopeo login registry.example.com
saola images export ./redis-pkg -r registry.example.com/middleware --dry-run
saola images export ./redis-pkg \
  -r registry.example.com/middleware -o redis-images.tar
```

Dry-run lists candidate references; the next export command probes and downloads images. Also inventory optional features and non-default conditional branches; see Section 3.7 for discovery coverage.

**Step 2: transfer the delivery files.** Copy these items together into the destination machine's working directory:

- `redis-pkg/`: the complete package directory consumed by `saola install`.
- `redis-images.tar`: the image archive.
- `redis-images.tar.lock.json`: the matching image lock file.

The current `install` command accepts a directory. If you also use `saola build` to create a `.pkg` delivery artifact, do not pass that file directly as the installation directory.

**Step 3: import images in the destination environment.**

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

**Step 4: configure the image repository and install the package.** Follow the middleware package's README to configure deployment image references to match the import destination. Image import does not rewrite package or instance settings. Confirm that kubeconfig selects the intended cluster, then run:

```bash
saola validate ./redis-pkg
saola install ./redis-pkg --name redis-offline \
  --pkg-namespace middleware-operator --wait 5m
saola get package redis-offline
saola get baseline --package redis-offline --kind operator
saola get baseline --package redis-offline --kind middleware

# Select this package's baselines to create the required operator and instance
saola create
saola get all -n my-ns
```

`redis-offline` is the explicitly chosen package Secret name. Replace `my-ns` with the namespace selected during creation. For packages requiring a separate operator, create it before the middleware instance. After installation, check instance status and verify functionality with the middleware's protocol.

---

## 7. Interactive Creation Details

### 7.1 Interactive Flow

Run `saola create` (without the `-f` argument) to enter interactive creation mode, which uses the charmbracelet/huh library for terminal forms.

**Middleware creation flow**:

1. **Select resource type**: Middleware or MiddlewareOperator
2. **Select middleware component**: If installed packages contain multiple components (e.g., Redis, PostgreSQL), select the component type first
3. **Select Baseline**: Choose a specific MiddlewareBaseline under the selected component
4. **Fill in metadata**: Enter instance name and namespace
5. **Fill in necessary parameters**: Dynamically generated form based on the baseline's `spec.necessary` JSON Schema
6. **YAML preview**: Display the complete Middleware YAML to be created
7. **Confirm creation**: Create the resource after confirmation

**MiddlewareOperator creation flow**:

1. **Select resource type**: Choose MiddlewareOperator
2. **Select middleware component**: Same as above
3. **Select OperatorBaseline**: Choose a MiddlewareOperatorBaseline under the selected component
4. **Fill in metadata**: Enter instance name and namespace
5. **Configure Globe**: If the baseline contains `spec.globe` (image registry configuration), display editable input fields for each property, pre-filled with baseline defaults; only writes to `mo.spec.globe` when the user modifies at least one value
6. **YAML preview**: Display the complete MiddlewareOperator YAML
7. **Confirm creation**

### 7.2 JSON Schema Support

#### Nested YAML forms

The CLI recognizes a nested form when the root of `MiddlewareBaseline.spec.necessary` contains both `schema.type: object` and an object-valued `uiSchema`. Use a controller that supports this format. Keep legacy packages on OpenSaola v1.7.0.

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

`saola create` follows the field order and preserves numbers, booleans, empty strings and arrays. It asks for a length before prompting for items in a variable-length array. Selectors support `enum` and `oneOf` with constant choices. Passwords are masked during entry and in the YAML preview. The CLI prompts for hidden fields without defaults, including the target image repository.

Submit only business values. Include all declared fields, including properties of array items. The form's `required` lists are UI hints. Interactive creation checks the assembled object against the schema, including conditional rules, before the preview. For `saola create -f`, supply the values directly in the manifest. The CLI leaves omitted fields unset.

```yaml
# Middleware.spec.necessary
replicas: 2
volumes:
  - size: 20Gi
    storageClass: standard
repository: registry.example.com/middleware
```

Validation, builds, directory upgrades and image discovery render templates using offline samples. These samples never populate an instance. For a constraint that prevents sample generation, supply a valid `default` or `examples` in the field schema. Keep real credentials out of samples. Image discovery covers only branches selected during rendering.

#### Legacy JSON string forms

The following field types apply to legacy forms.

| Type | Form Component | Validation Rules |
|------|---------------|-----------------|
| `string` | Text input | `required` validation, `pattern` regex validation |
| `int`, `integer` | Text input | Validates an integer and its bounds, then writes an integer |
| `number` | Text input | Validates a finite number and its bounds, then writes a number |
| `bool`, `boolean` | Dropdown select | Writes the selected `true` or `false` as a boolean |
| `password` | Password input (hidden) | `required` validation, multiple `patterns` regex validation |
| `enum` | Dropdown select | Accepts a comma-separated string or an array of strings |
| `version` | Dropdown select / Text input | Options from package metadata's `app.version` list; falls back to text input when no list is available |
| `storageClass` | Dropdown select / Text input | Options from cluster's StorageClass list; falls back to text input when unavailable |

**FieldSchema structure**:

| Field | Type | Description |
|-------|------|-------------|
| `type` | string | Field type (required, skipped if empty) |
| `label` | string | Human-readable display name |
| `required` | bool | Whether the field is required |
| `default` | interface{} | Default value |
| `description` | string | Supplementary description |
| `placeholder` | string | Hint text for empty input |
| `pattern` | string | Regex validation (used by string type) |
| `min` | Number or numeric string | Inclusive lower bound for numeric fields |
| `max` | Number or numeric string | Inclusive upper bound for numeric fields |
| `options` | String or array of strings | Enum options, e.g. `"ClusterIP,NodePort"` or `["ClusterIP","NodePort"]` |
| `patterns` | []PatternRule | Multiple validation rules (used by password type) |

### 7.3 Parameter Validation

- **Required validation**: Fields with `required=true` do not accept blank input.
- **Regex validation**: Regular expressions defined in `pattern` or `patterns` are used for input validation; description is displayed when a match fails.
- **Range validation** applies `min` and `max` to integers and numbers, including bounds set to zero.
- **Enum validation**: `enum` type only allows selection from `options`.

When a baseline declares a plain string at `spec.necessary.repository`, the form uses it as the default image repository. For an empty declaration, enter a registry prefix reachable from the cluster, such as `registry.example.com/middleware`.

**Value collection and nesting**:

Legacy form inputs are collected as a flat map keyed by dot-separated paths (e.g., `resource.postgresql.limits.cpu`), then converted to a nested structure via `BuildNecessaryValues()`:

```
{"resource.postgresql.limits.cpu": "1"}
  -->
{"resource": {"postgresql": {"limits": {"cpu": "1"}}}}
```

---

## 8. Output Formats

### 8.1 Table Format

The default MID and MO tables include `STATE`, `VERSION` and `UPGRADE`. For an MO, `READY` and `RUNTIME` refer to the primary Deployment. Use `-o wide` to show labels. See [Check an instance upgrade](#check-an-instance-upgrade) for upgrade states.

### 8.2 JSON Format

Named `get middleware`, `get operator` and `get action` queries return one object, including additional fields from the API server. `get all -o json` returns one `apiVersion: v1`, `kind: List` object. Read `.items[]` to extract each resource’s kind, namespace and name.

```bash
saola get all -n my-ns -o json |
  jq -r '.items[] | [.kind, .metadata.namespace, .metadata.name] | @tsv'
```

### 8.3 YAML Format

Run `saola get operator my-redis-op -n my-ns -o yaml` to see the full status of one MO. `get all -o yaml` uses the same `List` structure as JSON. `create -f` accepts a single MID or MO manifest.

### 8.4 Name Format

`saola get all -n my-ns -o name` prints one `type/name` per line without group headers. To distinguish identical names across namespaces, use the JSON example above with `-A` in place of `-n my-ns`.

---

## 9. Configuration and Environment

### 9.1 Configuration File

saola-cli currently does not use a standalone configuration file. All configuration is passed via CLI flags and environment variables.

The `Config` struct contains the following fields:

| Field | Source (highest to lowest priority) | Default |
|-------|-------------------------------------|---------|
| `Kubeconfig` | `--kubeconfig` -> `$KUBECONFIG` | empty (uses `~/.kube/config`) |
| `Context` | `--context` | empty (uses kubeconfig default context) |
| `Namespace` | `--namespace` → manifest namespace (`create -f` only) → `SAOLA_NAMESPACE` | Named MO operations require an explicit namespace. See [2.2 Namespace Options](#22-namespace-options). |
| `PkgNamespace` | `--pkg-namespace` -> `$SAOLA_PKG_NAMESPACE` | `middleware-operator` |
| `LogLevel` | `--log-level` | `info` |
| `NoColor` | `--no-color` | `false` |

### 9.2 Environment Variables

See [2.5 Environment Variables](#25-environment-variables).

---

## 10. Data Flow with Other Projects

### 10.1 saola-cli --> dataservice-baseline (Consuming Packages)

saola-cli's `build` / `install` commands package the local directories produced by the dataservice-baseline project build into TAR archives. The package directory contains:

- `metadata.yaml`: Package metadata
- `baselines/`: YAML/JSON definitions for MiddlewareBaseline, MiddlewareOperatorBaseline, MiddlewareActionBaseline
- `configurations/`: CUE/Go configuration templates
- `actions/`: Action execution templates
- `crds/`: CRD definition files

### 10.2 saola-cli --> OpenSaola (Creating K8s Resources)

saola-cli creates the following resources in the Kubernetes cluster, consumed by OpenSaola:

| Resource Type | Creation Method | OpenSaola Behavior |
|--------------|-----------------|-------------------|
| Secret (package) | `saola install` / `saola upgrade` | Watches `install` annotation, decompresses TAR, loads baseline/config/action templates |
| Middleware CR | `saola create` | Reconcile loop: find package -> render templates -> deploy underlying resources -> report status |
| MiddlewareOperator CR | `saola create` | Reconcile loop: deploy operator deployment -> readiness check -> report status |
| MiddlewareAction CR | `saola run` | Reconcile loop: execute one-off operation -> report status |

### 10.3 Complete Data Flow Diagram

```text
Package directory ── saola build ──→ local .pkg archive
Package directory ── saola install / upgrade ──→ Secret ──→ activation
Manifest ── saola create ──→ MO / MID ──→ managed resources
saola upgrade operator / middleware ──→ instance request ──→ Updating
saola run ──→ MiddlewareAction ──→ action result
```

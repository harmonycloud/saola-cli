# Saola CLI

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev/)

**English** | [中文](README_zh.md)

The command-line tool for [OpenSaola](https://github.com/harmonycloud/opensaola) — manage middleware lifecycle on Kubernetes: package installation, instance creation, status monitoring, version upgrades, and resource cleanup.

## Features

- **kubectl-style** — verb + resource type (`get`/`create`/`delete`/`describe`), minimal learning curve
- **Interactive creation** — TUI form guides baseline selection and parameter input, no manual YAML needed
- **Bilingual** — `--lang zh|en` switches all help text and output messages
- **Package management** — build, install, upgrade, and uninstall middleware packages (zstd-compressed TAR)
- **Image delivery** — discover package images, export OCI/Docker archives, and import into offline registries
- **Instance upgrades** — Read publication status in `UPGRADE` and use `--wait` to track a specific package version and baseline.
- **Multiple output formats** — `table`/`yaml`/`json`/`wide`/`name` for easy scripting

## Supported Middleware

Saola manages the following middleware through OpenSaola operator packages:

| Middleware | Description | Repository |
|-----------|-------------|------------|
| MySQL | Relational database with master-slave and proxy modes | [harmonycloud/mysql](https://github.com/harmonycloud/mysql) |
| PostgreSQL | Advanced relational database with high-availability | [harmonycloud/postgresql](https://github.com/harmonycloud/postgresql) |
| Apache Kafka | Distributed event streaming platform | [harmonycloud/kafka](https://github.com/harmonycloud/kafka) |
| Redis | In-memory data store with sentinel and cluster modes | [harmonycloud/redis](https://github.com/harmonycloud/redis) |
| Elasticsearch | Distributed search and analytics engine | [harmonycloud/elasticsearch](https://github.com/harmonycloud/elasticsearch) |
| Apache ZooKeeper | Distributed coordination service | [harmonycloud/zookeeper](https://github.com/harmonycloud/zookeeper) |
| RabbitMQ | Message broker with AMQP support | [harmonycloud/rabbitmq](https://github.com/harmonycloud/rabbitmq) |

## Installation

> This guide covers [Saola CLI v1.2.0](https://github.com/harmonycloud/saola-cli/releases/tag/v1.2.0). Run `saola version` before using `upgrade --wait` in scripts. Version 1.1.0 lacks the `UPGRADE` column and can report success when the target package is rejected.

### Build from source

```bash
git clone --branch v1.2.0 https://github.com/harmonycloud/saola-cli.git
cd saola-cli
make build
```

The binary is at `bin/saola`. Copy it to your `$PATH`:

```bash
cp bin/saola /usr/local/bin/
```

### go install

```bash
go install github.com/harmonycloud/saola-cli/cmd/saola@v1.2.0
```

## Quick Start

```bash
# 1. Install a middleware package
saola install ./redis-pkg --pkg-namespace middleware-operator --wait 5m

# 2. Create an instance in my-ns. If it needs an operator, create the MO first and wait for readiness.
saola create -n my-ns

# 3. Check instance status
saola get middleware -n my-ns
saola get operator -n my-ns

# 4. View instance details
saola describe middleware my-redis -n my-ns
```

### Check an upgrade

After submitting an upgrade, read `UPGRADE` first. `VERSION` is the selected package version and `STATE` is the current reconciliation state.

```bash
saola get middleware my-redis -n my-ns
saola get operator my-redis-op -n my-ns
```

`InProgress` means work is pending, `Retrying` means publication failed and is being retried, `Succeeded` confirms publication, `Failed` reports the latest failure, and `-` means there is no record. **An available old instance can show `Available / Failed`.** Use `-o yaml` to read the `Updating` message in `status.conditions` for the version and cause. Verify the workload and application data after publication.

[Instance upgrade steps, waits and troubleshooting](docs/saola-cli-usage_en.md#check-an-instance-upgrade)

### Example: export images to an offline registry

This example uses `./redis-pkg` as the local package directory, `registry.example.com/middleware` as the source, and `registry.internal.example.com/middleware` as the destination. Replace these paths and addresses with your own. Install `skopeo` on both the export and import machines.

In the source environment:

```bash
# Validate the package and log in to the source registry
saola validate ./redis-pkg
skopeo login registry.example.com

# Preview candidates without downloading or checking image availability
saola images export ./redis-pkg -r registry.example.com/middleware --dry-run

# Export images, preserving multi-platform manifests by default
saola images export ./redis-pkg \
  -r registry.example.com/middleware \
  -o redis-images.tar
```

Copy **both `redis-images.tar` and `redis-images.tar.lock.json`** to the destination environment, then run:

```bash
skopeo login registry.internal.example.com
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware --dry-run
saola images import redis-images.tar \
  -r registry.internal.example.com/middleware
```

The images are now in the destination registry. Configure the package's image repository for deployment separately. See the [complete offline delivery example](docs/saola-cli-usage_en.md#65-offline-package-and-image-delivery) for the remaining steps.

### Example: export images for local Docker loading

Use the `docker` format for a single platform. The export machine needs Docker or nerdctl; this example uses Docker:

```bash
docker login registry.example.com
saola images export ./redis-pkg \
  -r registry.example.com/middleware \
  --format docker --platform linux/amd64 \
  -o redis-amd64.tar

# Run on the destination machine after copying the archive
docker load -i redis-amd64.tar
```

For ARM64, use `linux/arm64`. To include both architectures, use `--format docker-multi --platforms linux/amd64,linux/arm64`: export requires skopeo, and the destination Docker must use the containerd image store. See [image export and import](docs/saola-cli-usage_en.md#37-package-image-export-and-import) for format details.

## Command Reference

### Top-level Commands

| Command | Description |
|---------|-------------|
| `create` | Create Middleware / MiddlewareOperator from YAML or interactive TUI |
| `get` | List or view resources |
| `describe` | Show resource details (Spec, Status, Conditions) |
| `delete` | Delete resources |
| `run` | Trigger a MiddlewareAction (one-off operation) |
| `upgrade` | Upgrade package or Middleware / MiddlewareOperator instances |
| `install` | Install a middleware package to the cluster |
| `uninstall` | Uninstall a middleware package |
| `build` | Build a local directory into a zstd-compressed TAR (without installing) |
| `inspect` | View installed package contents and metadata |
| `images export <dir>` | Export package images as single-platform or multi-platform archives |
| `images import <archive>` | Push an OCI image archive to a target registry |
| `validate <dir>` | Validate a local package without a cluster connection |
| `disable package <name>` | Disable a package while retaining its Secret and published resources |
| `package` (`pkg`) | Package operations: build, validate, install, disable, uninstall, upgrade, list, inspect |
| `completion` | Generate Bash, Zsh, Fish, or PowerShell completion scripts |
| `help` | Show command help |
| `version` | Show version information |

### Resource Subcommands

Using `get` as an example — other verbs (`describe`/`delete`/`upgrade`) follow the same pattern:

| Subcommand | Alias | Description |
|------------|-------|-------------|
| `get middleware [name]` | `mw`, `mid` | List or view Middleware instances |
| `get operator [name]` | `op` | List or view MiddlewareOperator instances |
| `get action [name]` | `act` | List or view MiddlewareAction instances |
| `get baseline [name]` | `bl` | View baselines from installed packages |
| `get package [name]` | `pkg` | List or view installed packages |
| `get all` | - | Aggregate output of middleware + operator + action |

### upgrade Subcommands

Publish the target package first. Use the `version` in the package's `metadata.yaml` for `--to-version`. The application version is a separate setting. This example assumes package version `2.0.0` and a supported in-place upgrade.

```bash
saola upgrade ./redis-pkg-v2 --wait 5m
saola get package
```

For an Operator-backed instance, first upgrade the MO whose `spec.baseline` matches the MID’s `spec.operatorBaseline.name`. Skip this step for a direct-GVK instance.

```bash
saola upgrade operator my-redis-op -n my-ns --to-version 2.0.0 --wait 5m
```

Verify the primary Deployment rollout and read the original data through the old MID before upgrading it.

```bash
saola upgrade middleware my-redis -n my-ns --to-version 2.0.0 --wait 5m
```

Retry an identical package with `upgrade <directory>` and the original name. For changed contents, bump the package version and use a new Secret name. Without `--wait`, an instance upgrade only confirms submission or reuse.

### run Command

```bash
# Trigger an Action (e.g., backup, restore)
saola run <baseline> --middleware <mw-name> --params key1=val1,key2=val2 -n my-ns
```

## Global Flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--kubeconfig` | - | `$KUBECONFIG` or `~/.kube/config` | kubeconfig file path |
| `--context` | - | - | kubeconfig context |
| `--namespace` | `-n` | - | Target namespace |
| `--pkg-namespace` | - | `middleware-operator` | Namespace where package Secrets reside |
| `--lang` | - | `zh` | Language: `zh` (Chinese) / `en` (English) |
| `--log-level` | - | `info` | Log level: debug/info/warn/error |
| `--no-color` | - | `false` | Disable colored output |

Resource commands also support:

| Flag | Short | Description |
|------|-------|-------------|
| `--all-namespaces` | `-A` | List resources across all namespaces |
| `--output` | `-o` | Output format: `table`/`yaml`/`json`/`wide`/`name` |
| `--wait` | - | Timeout for waiting on operations (e.g., `5m`) |
| `--dry-run` | - | Preview changes without executing |

## Configuration

### Environment Variables

| Variable | Description |
|----------|-------------|
| `KUBECONFIG` | kubeconfig file path |
| `SAOLA_NAMESPACE` | Default namespace |
| `SAOLA_PKG_NAMESPACE` | Package Secret namespace (default: `middleware-operator`) |

### Priority

`-n` takes precedence over a manifest’s `metadata.namespace` and `SAOLA_NAMESPACE`. MID, Action and list queries can fall back to the selected context namespace, then `default`. For named MO operations, pass `-n` or set `SAOLA_NAMESPACE`. `--pkg-namespace` independently selects the package Secret namespace.

## Project Structure

```
saola-cli/
├── cmd/saola/          # Entry point
├── internal/
│   ├── app/            # Root command registration
│   ├── cmd/            # All subcommand implementations
│   │   ├── action/     # MiddlewareAction
│   │   ├── baseline/   # Baseline queries
│   │   ├── build/      # Package building
│   │   ├── create/     # Resource creation (with interactive TUI)
│   │   ├── delete/     # Resource deletion
│   │   ├── describe/   # Resource details
│   │   ├── get/        # Resource listing
│   │   ├── inspect/    # Package inspection
│   │   ├── install/    # Package installation
│   │   ├── middleware/  # Middleware resource group
│   │   ├── operator/   # MiddlewareOperator resource group
│   │   ├── pkgcmd/     # Package management commands
│   │   ├── upgrade/    # Upgrades
│   │   ├── uninstall/  # Package uninstallation
│   │   ├── run/        # Action execution
│   │   └── version/    # Version info
│   ├── client/         # Kubernetes client wrapper
│   ├── config/         # Configuration management
│   ├── consts/         # Project constants
│   ├── lang/           # Bilingual support (zh/en)
│   ├── packager/       # TAR/zstd packaging
│   ├── printer/        # Output formatting (table/yaml/json)
│   ├── version/        # Version info injection
│   └── waiter/         # Async wait logic
├── Makefile
└── go.mod
```

## Build & Test

```bash
# Build
make build          # compile to bin/saola

# Test
make test           # Go tests and cluster-free E2E script checks
make lint           # go vet static analysis

# Other
make tidy           # tidy go modules
make clean          # clean build artifacts
```

Version information is injected via ldflags:

```bash
saola version
# Version: <git-describe>
# Git Commit: <commit-sha>
# Build Date: <UTC-timestamp>
```

### Automated releases

The release workflow publishes Saola CLI independently:

- A push to `main` publishes version `dev-<12-character-sha>` as a workflow artifact only; it does not create a GitHub Release.
- A `vMAJOR.MINOR.PATCH` tag (optionally with a SemVer prerelease suffix) publishes an immutable GitHub Release with both Linux binaries, `SHA256SUMS`, SBOMs, signatures, and attestations.
- OpenSaola resolves published final Releases from its own Docker workflow.
- No `OPENSAOLA_DISPATCH_TOKEN` is required and no `repository_dispatch` event is sent.

Each release build contains static `linux/amd64` and `linux/arm64` binaries, `SHA256SUMS`, SPDX JSON SBOMs, and keyless Sigstore bundles. GitHub provenance attestations are associated with these files through GitHub's artifact attestation service; they are not files in `dist/` or GitHub Release assets. Stable Release assets are immutable: an existing asset must match byte-for-byte, a published release cannot be repaired in place, and a draft is published only after every uploaded asset is downloaded and verified. The version, full commit SHA, and UTC build date are derived from the triggering commit. Local release artifacts can be reproduced with:

```bash
make release-build
make release-checksums
```

## Managed CRD Types

Saola manages the following Kubernetes custom resources via the [OpenSaola](https://github.com/harmonycloud/opensaola) operator:

| CRD | Short | Description |
|-----|-------|-------------|
| Middleware | `mid` | Middleware instance |
| MiddlewareOperator | `mo` | Operator instance managing a middleware type |
| MiddlewareAction | `ma` | One-off operations (backup, restore, etc.) |
| MiddlewareBaseline | `mb` | Default spec template for middleware |
| MiddlewareOperatorBaseline | `mob` | Default spec template for operators |
| MiddlewarePackage | `mp` | Packaged middleware distribution unit |

## Documentation

- [Usage Guide](docs/saola-cli-usage_en.md) | [使用文档](docs/saola-cli-usage.md)
- [Package Image Export and Import](docs/saola-cli-usage_en.md#37-package-image-export-and-import)
- [Testing Guide](docs/testing-guide.md) | [Testing Guide (Chinese)](docs/testing-guide_zh.md)
- [OpenSaola Technical Documentation](https://github.com/harmonycloud/opensaola/blob/master/docs/opensaola-technical_en.md)
- [Package Authoring Guide](https://github.com/harmonycloud/opensaola/blob/master/docs/opensaola-packaging_en.md)
- [Troubleshooting Guide](https://github.com/harmonycloud/opensaola/blob/master/docs/troubleshooting.md)

## Contributing

Contributions are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

Copyright 2025 The OpenSaola Authors.

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for the full license text.

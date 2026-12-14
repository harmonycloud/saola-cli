# Saola CLI Testing Guide

**English** | [中文](testing-guide_zh.md)

This guide covers unit testing, building, end-to-end (E2E) testing, and CI checks for saola-cli.

## 1. Unit Tests

```bash
# Run Go tests and E2E cleanup regressions
make test

# Run a specific package with verbose output
go test ./internal/packager/... -v
go test ./internal/tarutil/... -v -run TestReadTarInfo
go test ./internal/printer/... -v
go test ./internal/lang/... -v
```

### Tests by package

| Package | Has Tests | Notes |
|---------|-----------|-------|
| `internal/packager` | Yes | TAR/zstd packaging logic |
| `internal/tarutil` | Yes | TAR read/write helpers |
| `internal/printer` | Yes | Output formatting (table/yaml/json) |
| `internal/lang` | Yes | Bilingual message lookup |
| `internal/config` | Yes | Configuration management |
| `internal/cmdutil` | Yes | Command utility helpers |
| `internal/k8s` | Yes | Kubernetes helpers |
| `internal/version` | Yes | Version info |
| `internal/waiter` | Yes | Async wait logic |
| `internal/cmd/pkgcmd` | Yes | Package management commands |
| `internal/cmd/operator` | Yes | Operator commands |
| `internal/cmd/middleware` | Yes | Middleware commands |
| `internal/cmd/create` | Yes | Resource creation |
| `internal/cmd/baseline` | Yes | Baseline queries |
| `internal/cmd/action` | Yes | Action commands |
| `internal/client` | Yes | Kubernetes client wrapper |
| `internal/app` | Yes | Root command registration |
| `internal/consts` | Yes | Constants |
| `internal/packages` | Yes | Package definitions |
| `internal/cmd/build` | Yes | Build command |
| `internal/cmd/delete` | Yes | Delete command |
| `internal/cmd/describe` | Yes | Describe command |
| `internal/cmd/get` | Yes | Get command |
| `internal/cmd/inspect` | Yes | Inspect command |
| `internal/cmd/install` | Yes | Install command |
| `internal/cmd/uninstall` | Yes | Uninstall command |
| `internal/cmd/upgrade` | Yes | Upgrade command |
| `internal/cmd/resource` | Yes | Resource command |
| `internal/cmd/run` | Yes | Run command |
| `internal/cmd/version` | Yes | Version command |
| `internal/cmd/disable` | Yes | Disable a package |
| `internal/cmd/images` | Yes | Image commands |
| `internal/images` | Yes | Image discovery and export |
| `internal/packagevalidator` | Yes | Local package validation |
| `internal/cmd/validate` | No | Command wrapper. Validation logic is tested in internal/cmd/pkgcmd. |
| `cmd/saola` | Yes | Exit codes, upgrade waits and table output |

## 2. Build

```bash
# Build the binary
make build

# Verify the build
./bin/saola version
```

The build reports the following version information.

```
Version: <git-describe>
Git Commit: <commit-hash>
Build Date: <timestamp>
```

## 3. E2E on a disposable cluster

`make test` uses a loopback Kubernetes API and temporary command stubs to check exit codes, upgrade waits, the `UPGRADE` column, waits for server-named Actions and script cleanup. These checks also run individually without a cluster.

```bash
go test ./cmd/saola -count=1 -v
go test ./internal/cmd/action -run '^TestActionRunWait$' -count=1 -v
bash hack/e2e-cleanup_test.sh
```

`make test-e2e` modifies the current cluster. Use a disposable cluster, confirm the kubectl context, and make sure the CLI uses the same kubeconfig. Prepare Bash, kubectl, jq, a running OpenSaola controller and images available to the nodes. The default two-shard, two-replica ClickHouse sample requires the `standard` storage class and a reachable ZooKeeper service at `zookeeper.zoo1ns`.

```bash
kubectl config current-context
kubectl get storageclass standard
kubectl -n zoo1ns get service zookeeper
PKG_DIR=../dataservice-baseline/clickhouse make test-e2e
```

| Variable | Default behavior |
|---|---|
| `PKG_DIR` | Required. Supply a package directory matching the samples. |
| `SAOLA` | Build and use `./bin/saola`. Set another path to use a prebuilt CLI. |
| `OPENSAOLA_DIR` | Use the deployed controller. Set a source directory to build the image, install CRDs and deploy the controller. |
| `OPERATOR_IMG` | Use `opensaola:latest` for controller builds. Make sure the nodes can access it. |
| `PKG_NS` / `NS` | Place the package in `middleware-operator` and instances in `e2e-test`. |
| `PKG_NAME` | Generate `saola-e2e-<timestamp>-<pid>`. Refuse installation if a Secret with that name already exists. |
| `SAMPLES` | Read both ClickHouse samples from `./docs/e2e-samples`. Point to an empty directory to test only package operations and command output. |
| `EXPECTED_CH_PODS` | Expect at least four ClickHouse pods. |

### What a passing run means

1. The package becomes enabled. The script checks its contents and baselines, rewrites sample namespaces and package labels in memory, and creates the MO and MID. Creation fails if an instance with that name already exists.
2. The MO Deployment rolls out, the MID becomes available and ClickHouseInstallation reaches `Completed`. A temporary table tests SQL writes and reads in one session.
3. The CLI runs `upgrade --to-version <current-package-version> --wait 5m` for each created MO and MID. The script verifies the UID, package name, version, cleared upgrade markers and the current generation's `Updating=True` with `reason=UpdatingSuccess`. This tests republication of one version. A cross-version test requires separate source and target packages.
4. The script checks output formats and expected failures. On exit, the script checks each UID before removing an object it created. It deletes the MID and waits for its ClickHouseInstallation to disappear before deleting the MO. It then runs `saola uninstall --wait 5m`. A changed UID, timeout or cleanup error stops further cleanup and returns a nonzero exit code, preserving any earlier test failure.

Look for `saola-cli E2E TEST PASSED` and exit code 0. Check `SKIP` lines for missing samples and skipped instance steps. Namespaces, CRDs, controllers and external dependencies remain. If installation stopped before recording a UID, check the package name in the log before handling any leftover resources.

## 4. CI Checks

```bash
make lint
make test
bash hack/release-metadata_test.sh
go test -race ./... -count=1
golangci-lint run
make build
```

CI runs cleanup regressions and the Go race detector without a cluster. Run `make test-e2e` separately on a real test cluster.

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| `make build` fails with missing module | Dependency not fetched | Run `make tidy` first |
| `saola get package` returns empty | Package not installed or wrong namespace | Check `--pkg-namespace` flag |
| Operator stuck in `Pending` | CRDs not installed | Run `kubectl apply -f $PKG_DIR/crds/` |
| Middleware stuck in `Pending` | Operator not ready | Check MO state `Available` and its Deployment rollout |
| `Cleanup incomplete` | Changed UID, pending deletion or package still in use | Check the namespace, instance, operator logs and package name. Keep the operator running until finalization completes. |
| `connection refused` errors | kubeconfig not set | Check `KUBECONFIG` env var or `--kubeconfig` flag |

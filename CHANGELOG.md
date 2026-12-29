# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.4.0] - 2026-12-29

### Added
- Review a blocked middleware or operator publication with `saola resolve`. Preview the affected field in Chinese, English or JSON and submit one decision for the current review when the controller offers it.
- Show `Conflict` and `Resolving` separately in the upgrade column and print the review command when a waiting upgrade needs input.

## [1.3.0] - 2026-12-17

### Added
- Interactive `saola create` supports nested YAML forms in `MiddlewareBaseline.spec.necessary`. It preserves typed values, ordered arrays, boolean false and empty strings, and validates conditional rules before displaying the preview. Passwords are masked in the preview.
- Use a controller with nested form support, starting with OpenSaola v1.8.0. With OpenSaola v1.7.0, keep using legacy packages. File-based creation continues to submit the supplied values.

### Fixed
- `validate`, `build`, directory upgrades and image discovery render typed offline samples for nested forms. Descriptors no longer reach templates as business values. Sample values are never submitted when creating instances.

## [1.2.0] - 2026-12-15

### Added
- `get middleware` and `get operator` show the selected package `VERSION` and an independent `UPGRADE` column in table and wide output. The summary distinguishes in-flight work, retries, success, failure and missing history.
- Command tests exercise upgrade waits, process exit codes, status tables and server-generated Action names. `make test` and CI also check E2E cleanup without a cluster.

### Changed
- `upgrade middleware` and `upgrade operator` reuse an outstanding request for the same version and baseline. A different queued request is rejected. Replacing an unfinished publication with another target emits a warning.
- Package publication stages a versioned Secret before activation. `upgrade <directory>` can resume an interrupted publication or reactivate an identical package. Changed contents require a new version and Secret name. Review [publication permissions](docs/saola-cli-usage_en.md#saola-pkg-install) before upgrading the CLI.
- JSON and YAML queries for instances and Actions preserve fields returned by the API. `get all` emits one Kubernetes `List` in these formats. Use `.items[]` to process it.
- E2E uses the deployed controller by default. Set `OPENSAOLA_DIR` to opt into a rebuild and redeployment. See the [testing guide](docs/testing-guide.md).

### Fixed
- `upgrade --wait` checks the original UID, requested package version and baseline, pending work and observed state. It reports a rejected target even if the old instance remains `Available`, and keeps waiting through retryable publication errors.
- Honor merged kubeconfig files and the selected context namespace where supported. Preserve explicit `operatorBaseline.gvkName` during creation and read all baseline documents in a package.
- Recognize legacy `zeus-operator` packages, reject unrelated Secrets and avoid repeated Secret reads during baseline discovery. Reject duplicate definitions during validation.
- Improve image discovery in rendered configurations and controller arguments, try alternate repositories for a requested platform, and detect lock entries missing from the archive before pushing.
- Limit E2E cleanup to resources created by the run. Check identity, wait for ClickHouse finalization before removing its operator, and report failed cleanup or unexpected success in negative tests.

## [1.1.0] - 2026-10-24

### Added
- `saola images export --format docker-multi` creates a root OCI layout for multi-platform Docker loading, with `--platforms` defaulting to `linux/amd64,linux/arm64`.
- Multi-platform exports check that every image has all required architectures before downloading layers and try subsequent candidate repositories when a repository lacks a required platform.
- English and Chinese examples for offline package delivery, image export/import, local validation, and the public command surface.

### Fixed
- Middleware creation checks for a MiddlewareOperator whose `spec.baseline` matches the referenced OperatorBaseline, avoiding false missing-operator warnings when the instance and baseline names differ.
- Check archive close errors in image tests so release candidates pass the configured lint checks.

### Compatibility
- Multi-platform export requires `skopeo`; loading the resulting archive requires Docker's containerd image store. Use `--format docker --platform <platform>` for older single-platform Docker environments.
- The experimental SSA migration commands were removed before release. This release does not expose `migrate ssa`; OpenSaola establishes resource-intent records during normal updates without a bulk CLI migration.

## [1.0.0] - 2026-07-13

### Added
- First stable release of the CLI, including middleware/package lifecycle commands and image discovery, export, and import.
- Reproducible Linux AMD64 and ARM64 binaries, SHA-256 checksums, SBOMs, and signed release artifacts.

## [0.1.0] - 2025-01-01

### Added
- kubectl-style CLI with verb + resource commands (get/create/delete/describe/upgrade/run)
- Interactive TUI creation for Middleware and MiddlewareOperator with JSON Schema support
- Bilingual support (--lang zh|en) for all commands and help text
- Package management: build, install, upgrade, uninstall, inspect
- Multiple output formats: table, yaml, json, wide, name
- Middleware and Operator version upgrade with --wait support
- MiddlewareAction triggering via run command
- Baseline and package content inspection
- Apache License 2.0
- GitHub Actions CI (lint, test, build)
- Comprehensive usage documentation (Chinese + English)

### Fixed
- Module path migrated from internal gitea to gitee.com/opensaola
- All zeus-operator references renamed to opensaola
- Kubeconfig credentials removed from repository
- Binary removed from git tracking
- E2E test report sanitized (internal IPs removed)

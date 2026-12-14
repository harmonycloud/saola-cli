#!/usr/bin/env bash
# Exercise the real EXIT trap with isolated clients. Never contact a cluster.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export PATH="$tmp:$PATH" SAOLA="$tmp/saola" KUBECONFIG="$tmp/no-cluster" OPENSAOLA_DIR=""
export PKG_DIR="$tmp" SAMPLES="$tmp" NS=demo PKG_NS=packages PKG_NAME=zzz-test

cat > "$tmp/kubectl" <<'STUB'
#!/usr/bin/env bash
set -eu
echo "kubectl $*" >> "$LOG"
case "$*" in
  "get secret zzz-test "*" -o name")
    if [ "$SCENARIO" = existing ]; then echo secret/zzz-test; fi ;;
  "get secret zzz-test "*"packageversion"*) echo 1.0.0 ;;
  "get secret zzz-test "*)
    if [[ "$SCENARIO" = replaced && "$*" = *--ignore-not-found* ]]; then echo successor; else echo original; fi ;;
  "create --dry-run=client "*clickhouse-operator.yaml*) echo mo ;;
  "create --dry-run=client "*clickhouse-middleware.yaml*) echo mid ;;
  "create -f - "*)
    read -r kind
    if [ "$kind" = mid ] && [ "$SCENARIO" = existing-mid ]; then exit 6; fi
    echo "$kind-uid" ;;
  "wait -n demo mid/my-clickhouse "*) exit 7 ;;
  "get mo clickhouse-operator "*) echo mo-uid ;;
  "get mid my-clickhouse "*) if [ "$SCENARIO" = replaced-mid ]; then echo successor; else echo mid-uid; fi ;;
  "wait --for=delete chi/my-clickhouse "*) if [ "$SCENARIO" = blocked-chi ]; then exit 1; fi ;;
esac
STUB

cat > "$SAOLA" <<'STUB'
#!/usr/bin/env bash
set -eu
echo "saola $*" >> "$LOG"
case "$*" in
  "install "*)
    if [ "$SCENARIO" = rejected ]; then exit 1; fi
    if [ -f "$LOG.installed" ] && [ "$SCENARIO" != duplicate-allowed ]; then exit 1; fi
    touch "$LOG.installed" ;;
  "get package "*)
    printf '%s\n' aaa-unrelated zzz-test ;;
  "describe middleware nonexistent"*) if [ "$SCENARIO" != describe-allowed ]; then exit 1; fi ;;
  "inspect nonexistent"*) if [ "$SCENARIO" != inspect-allowed ]; then exit 1; fi ;;
  "inspect zzz-test"*) if [ "$SCENARIO" = interrupted ]; then exit 7; fi ;;
  "uninstall "*) if [ "$SCENARIO" = in-use ]; then exit 1; fi ;;
esac
STUB
# Only the create/cleanup sequence is under test here. Pass the sample kind
# through the pipeline without requiring jq or a Kubernetes installation.
printf '%s\n' '#!/usr/bin/env bash' 'cat' > "$tmp/jq"
chmod +x "$tmp/kubectl" "$SAOLA" "$tmp/jq"

check() {
  export SCENARIO=$1 LOG="$tmp/$1.log"
  local code=0 actual
  bash scripts/e2e-test.sh >"$LOG.output" 2>&1 || code=$?
  actual=$(grep -E '^kubectl (delete |wait --for=delete )|^saola uninstall ' "$LOG" || true)
  if [ "$code" != "$2" ] || [ "$actual" != "$3" ]; then
    echo "Unexpected exit code ($code) or cleanup sequence during $1" >&2
    cat "$LOG" "$LOG.output" >&2
    exit 1
  fi
  if [ "$code" = 0 ]; then
    grep -Fxq 'saola-cli E2E TEST PASSED' "$LOG.output"
  elif grep -q 'TEST PASSED' "$LOG.output"; then
    echo "Reported success on failure during $1" >&2
    exit 1
  fi
  echo "PASS E2E cleanup: $1"
}

uninstall='saola uninstall zzz-test --pkg-namespace packages --wait 5m'
check success 0 "$uninstall"
check existing 1 ""
if grep -q '^saola install ' "$LOG"; then exit 1; fi
check rejected 1 ""
check interrupted 7 "$uninstall"
check replaced 1 ""
check in-use 1 "$uninstall"
check duplicate-allowed 1 "$uninstall"
check describe-allowed 1 "$uninstall"
check inspect-allowed 1 "$uninstall"

# Fail while waiting for the MID. Cleanup must leave the operator running
# until the CHI is gone, and preserve the original exit code even on timeout.
touch "$SAMPLES/clickhouse-operator.yaml" "$SAMPLES/clickhouse-middleware.yaml"
remove_mid='kubectl delete mid my-clickhouse -n demo --timeout=300s
kubectl wait --for=delete chi/my-clickhouse -n demo --timeout=300s'
remove_mo='kubectl delete mo clickhouse-operator -n demo --timeout=300s'
check instance-error 7 "$remove_mid
$remove_mo
$uninstall"
check blocked-chi 7 "$remove_mid"
grep -q 'Cleanup incomplete' "$LOG.output"
check existing-mid 6 "$remove_mo
$uninstall"
check replaced-mid 7 ""

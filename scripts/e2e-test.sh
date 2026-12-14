#!/bin/bash
set -euo pipefail

# saola-cli E2E Test Script
# Run only on a disposable cluster with kubectl, jq and OpenSaola.

SAOLA=${SAOLA:-./bin/saola}
PKG_DIR=${PKG_DIR:-}
PKG_NS=${PKG_NS:-middleware-operator}
NS=${NS:-e2e-test}
SAMPLES=${SAMPLES:-./docs/e2e-samples}
OPENSAOLA_DIR=${OPENSAOLA_DIR:-}
OPERATOR_IMG=${OPERATOR_IMG:-opensaola:latest}
PKG_NAME=${PKG_NAME:-saola-e2e-$(date +%s)-$$}
EXPECTED_CH_PODS=${EXPECTED_CH_PODS:-4}

if [ -z "$PKG_DIR" ]; then
  echo "Usage: PKG_DIR=/path/to/middleware/package ./scripts/e2e-test.sh"
  echo ""
  echo "Example:"
  echo "  PKG_DIR=../dataservice-baseline/clickhouse ./scripts/e2e-test.sh"
  exit 1
fi

# Prerequisite checks
if [ -f "$SAMPLES/clickhouse-operator.yaml" ] || [ -f "$SAMPLES/clickhouse-middleware.yaml" ]; then
  command -v jq >/dev/null 2>&1 || { echo "ERROR: jq not found"; exit 1; }
fi
command -v kubectl >/dev/null 2>&1 || { echo "ERROR: kubectl not found"; exit 1; }
kubectl cluster-info >/dev/null 2>&1 || { echo "ERROR: cluster not reachable"; exit 1; }

echo "========================================="
echo "  saola-cli E2E Test"
echo "========================================="
echo "Package: $PKG_DIR"
echo "Package Secret: $PKG_NS/$PKG_NAME"
echo "Package NS: $PKG_NS"
echo "Test NS: $NS"
echo ""

# Record ownership only after a successful create. A configured name alone
# never authorizes cleanup, even when the test fails during setup.
PKG_UID=
MO_UID=
MID_UID=
MO_NAME=clickhouse-operator
MID_NAME=my-clickhouse

cleanup_owned() {
  local kind=$1 ns=$2 name=$3 uid=$4 current
  [ -n "$uid" ] || return 0
  current=$(kubectl get "$kind" "$name" -n "$ns" --ignore-not-found -o jsonpath='{.metadata.uid}') || return 1
  [ -n "$current" ] || return 0
  if [ "$uid" != "$current" ]; then
    echo "Refusing to clean up replaced $kind $ns/$name" >&2
    return 1
  fi
  if [ "$kind" = secret ]; then
    "$SAOLA" uninstall "$name" --pkg-namespace "$ns" --wait 5m
  else
    kubectl delete "$kind" "$name" -n "$ns" --timeout=300s
  fi
}

cleanup_middleware() {
  [ -n "$MID_UID" ] || return 0
  cleanup_owned mid "$NS" "$MID_NAME" "$MID_UID" || return 1
  # The ClickHouse operator must stay up until it has finalized this CHI.
  kubectl wait --for=delete "chi/$MID_NAME" -n "$NS" --timeout=300s
}

cleanup() {
  local code=$?
  echo "=== Cleanup (exit code: $code) ==="
  # Stop before removing dependencies of an object we could not safely remove.
  if ! (cleanup_middleware &&
        cleanup_owned mo "$NS" "$MO_NAME" "$MO_UID" &&
        cleanup_owned secret "$PKG_NS" "$PKG_NAME" "$PKG_UID"); then
    echo "Cleanup incomplete. Check $NS and package $PKG_NS/$PKG_NAME." >&2
    if [ "$code" = 0 ]; then code=1; fi
  elif [ "$code" = 0 ]; then
    echo "saola-cli E2E TEST PASSED"
  fi
  exit "$code"
}
trap cleanup EXIT

# Phase 0: Use the deployed controller unless a source tree is specified.
echo ""
echo "=== Phase 0: Build and Deploy ==="

echo "--- 0.1: Build saola-cli ---"
if [ "$SAOLA" = ./bin/saola ]; then make build; fi
"$SAOLA" version

if [ -z "$OPENSAOLA_DIR" ]; then
  echo "Using the deployed OpenSaola controller"
else
  echo "--- 0.2: Build operator image ---"
  (cd "$OPENSAOLA_DIR" && make docker-build IMG="$OPERATOR_IMG") 2>&1 | tail -5

  echo "--- 0.3: Install CRDs ---"
  (cd "$OPENSAOLA_DIR" && make install) 2>&1 | tail -3

  echo "--- 0.4: Deploy operator ---"
  (cd "$OPENSAOLA_DIR" && make deploy IMG="$OPERATOR_IMG") 2>&1 | tail -3

  echo "--- 0.5: Wait for operator ready ---"
  kubectl wait --for=condition=available --timeout=120s \
    deploy/opensaola-controller-manager -n opensaola-system

  echo "--- 0.6: Verify operator ---"
  kubectl get pods -n opensaola-system
  ERRORS=$(kubectl logs -n opensaola-system deploy/opensaola-controller-manager --tail=20 2>&1 | grep -i 'error\|panic' || true)
  if [ -n "$ERRORS" ]; then
    echo "WARNING: Operator logs contain errors:"
    echo "$ERRORS"
  fi
fi

# Create namespaces
echo ""
echo "=== Step 1: Create namespaces ==="
ensure_namespace() {
  local current
  current=$(kubectl get namespace "$1" --ignore-not-found -o name)
  if [ -z "$current" ]; then kubectl create namespace "$1"; fi
}
ensure_namespace "$PKG_NS"
ensure_namespace "$NS"

# Phase A: Package management
echo ""
echo "=== Phase A: Package Management ==="
echo "--- A1: Install package ---"
if [[ ! "$PKG_NAME" =~ ^[a-z0-9][a-z0-9.-]*$ ]]; then
  echo "Invalid package Secret name: $PKG_NAME" >&2
  exit 1
fi
existing=$(kubectl get secret "$PKG_NAME" -n "$PKG_NS" --ignore-not-found -o name)
if [ -n "$existing" ]; then
  echo "Refusing to reuse existing Secret $PKG_NS/$PKG_NAME" >&2
  exit 1
fi
"$SAOLA" install "$PKG_DIR" --name "$PKG_NAME" --pkg-namespace "$PKG_NS"
PKG_UID=$(kubectl get secret "$PKG_NAME" -n "$PKG_NS" -o jsonpath='{.metadata.uid}')
test -n "$PKG_UID"
kubectl wait -n "$PKG_NS" "secret/$PKG_NAME" --for='jsonpath={.metadata.labels.middleware\.cn/enabled}=true' --timeout=5m
PKG_VERSION=$(kubectl get secret "$PKG_NAME" -n "$PKG_NS" -o jsonpath='{.metadata.labels.middleware\.cn/packageversion}')
test -n "$PKG_VERSION"

echo "--- A2: Get package ---"
"$SAOLA" get package "$PKG_NAME" --pkg-namespace "$PKG_NS"

echo "--- A3: Inspect ---"
"$SAOLA" inspect "$PKG_NAME" --pkg-namespace "$PKG_NS" 2>&1 | sed -n '1,15p'

echo "--- A4: Baselines ---"
"$SAOLA" get baseline --package "$PKG_NAME" --pkg-namespace "$PKG_NS"
"$SAOLA" get baseline --package "$PKG_NAME" --kind operator --pkg-namespace "$PKG_NS"
"$SAOLA" get baseline --package "$PKG_NAME" --kind action --pkg-namespace "$PKG_NS"

# Use create, never apply, for the two named instances. Override the sample's
# fixed namespace and package labels without editing the source files.
create_sample() {
  kubectl create --dry-run=client -f "$1" -o json |
    jq -e --arg ns "$NS" --arg pkg "$PKG_NAME" --arg ver "$PKG_VERSION" --arg kind "$2" --arg name "$3" '
      select(.kind == $kind and .metadata.name == $name)
      | .metadata.namespace = $ns
      | .metadata.labels["middleware.cn/packagename"] = $pkg
      | .metadata.labels["middleware.cn/packageversion"] = $ver' |
    kubectl create -f - -n "$NS" -o jsonpath='{.metadata.uid}'
}

# Phase B: Operator deployment (if samples exist)
if [ -f "$SAMPLES/clickhouse-operator.yaml" ]; then
  echo "=== Phase B: Operator Deployment ==="
  kubectl apply -f "$PKG_DIR/crds/"
  MO_UID=$(create_sample "$SAMPLES/clickhouse-operator.yaml" MiddlewareOperator "$MO_NAME")
  test -n "$MO_UID"
  kubectl wait -n "$NS" "mo/$MO_NAME" --for='jsonpath={.status.state}=Available' --timeout=3m

  echo "--- B4: Verify ---"
  "$SAOLA" get operator -n "$NS"
  kubectl get pods -n "$NS"

  echo "--- B4a: Verify operator pods ---"
  kubectl rollout status "deployment/$MO_NAME" -n "$NS" --timeout=3m
else
  echo "SKIP: Phase B — no operator sample at $SAMPLES/clickhouse-operator.yaml"
fi

# Phase C: Middleware deployment (if samples exist)
if [ -f "$SAMPLES/clickhouse-middleware.yaml" ]; then
  echo ""
  echo "=== Phase C: Middleware Deployment ==="
  MID_UID=$(create_sample "$SAMPLES/clickhouse-middleware.yaml" Middleware "$MID_NAME")
  test -n "$MID_UID"
  kubectl wait -n "$NS" "mid/$MID_NAME" --for='jsonpath={.status.state}=Available' --timeout=5m

  echo "--- C3: Verify ---"
  "$SAOLA" get middleware -n "$NS"
  "$SAOLA" get all -n "$NS"
  kubectl get pods -n "$NS"

  echo "--- C3a: Wait for ClickHouse workload health (max 8min) ---"
  for i in $(seq 1 96); do
    CH_RUNNING=$(kubectl get pods -n "$NS" -l clickhouse.altinity.com/chi=my-clickhouse --no-headers 2>/dev/null | awk '$3 == "Running" { count++ } END { print count + 0 }')
    CH_TOTAL=$(kubectl get pods -n "$NS" -l clickhouse.altinity.com/chi=my-clickhouse --no-headers 2>/dev/null | awk 'END { print NR + 0 }')
    CHI_STATUS=$(kubectl get chi my-clickhouse -n "$NS" -o jsonpath='{.status.status}' 2>/dev/null || echo "unknown")
    echo "ClickHouse health attempt $i: pods $CH_RUNNING/$CH_TOTAL Running, CHI=$CHI_STATUS"
    if [ "$CH_RUNNING" -ge "$EXPECTED_CH_PODS" ] && [ "$CH_TOTAL" -ge "$EXPECTED_CH_PODS" ] && [ "$CHI_STATUS" = "Completed" ]; then
      break
    fi
    if [ "$i" -eq 96 ]; then
      echo "FAIL: ClickHouse workload not healthy after 8 minutes"
      kubectl get chi,pods,svc,pvc -n "$NS" 2>/dev/null || true
      exit 1
    fi
    sleep 5
  done
  SVC_COUNT=$(kubectl get svc -n "$NS" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  PVC_COUNT=$(kubectl get pvc -n "$NS" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  echo "Services: $SVC_COUNT, PVCs: $PVC_COUNT"

  echo "--- C3b: Verify ClickHouse SQL smoke ---"
  CH_POD=$(kubectl get pods -n "$NS" -l clickhouse.altinity.com/chi=my-clickhouse -o jsonpath='{.items[0].metadata.name}')
  SQL_RESULT=$(kubectl exec -n "$NS" "$CH_POD" -- clickhouse-client --multiquery --query "
    CREATE TEMPORARY TABLE saola_e2e_smoke (id UInt8, value UInt8) ENGINE = Memory;
    INSERT INTO saola_e2e_smoke VALUES (2, 3);
    SELECT id, value FROM saola_e2e_smoke ORDER BY id FORMAT TSV;")
  if [ "$SQL_RESULT" != $'2\t3' ]; then
    echo "FAIL: Unexpected ClickHouse SQL result: $SQL_RESULT"
    exit 1
  fi
  echo "ClickHouse SQL result: $SQL_RESULT"
else
  echo "SKIP: Phase C — no middleware sample at $SAMPLES/clickhouse-middleware.yaml"
fi

# Phase C.5: This one-package smoke test republishes the current version.
# Check the actual CLI and publication receipt, not just the old Available state.
upgrade_instance() {
  local kind=$1 resource=$2 name=$3 uid=$4
  "$SAOLA" upgrade "$kind" "$name" -n "$NS" --to-version "$PKG_VERSION" --wait 5m
  kubectl get "$resource" "$name" -n "$NS" -o json |
    jq -e --arg uid "$uid" --arg pkg "$PKG_NAME" --arg version "$PKG_VERSION" '
      .metadata as $m |
      $m.uid == $uid and $m.labels["middleware.cn/packagename"] == $pkg and
      $m.labels["middleware.cn/packageversion"] == $version and
      ($m.annotations["middleware.cn/update"] == null) and
      ($m.annotations["middleware.cn/baseline"] == null) and
      ($m.annotations["middleware.cn/pending-upgrade"] == null) and
      .status.state == "Available" and .status.observedGeneration == $m.generation and
      any(.status.conditions[]?; .type == "Updating" and .status == "True" and
        .reason == "UpdatingSuccess" and .observedGeneration == $m.generation)'
}

if [ -n "$MO_UID" ]; then upgrade_instance operator mo "$MO_NAME" "$MO_UID"; fi
if [ -n "$MID_UID" ]; then upgrade_instance middleware mid "$MID_NAME" "$MID_UID"; fi

# Phase D: Output formats
echo ""
echo "=== Phase D: Output Formats ==="
"$SAOLA" get all -n "$NS"
"$SAOLA" get middleware -n "$NS" -o yaml 2>&1 | sed -n '1,10p'
"$SAOLA" get operator -n "$NS" -o json 2>&1 | sed -n '1,10p'
"$SAOLA" --lang en get all -n "$NS"

# Phase D.5: Error scenarios
echo ""
echo "=== Phase D.5: Error Scenarios ==="
echo "--- D5.1: Duplicate package install ---"
if ! "$SAOLA" install "$PKG_DIR" --name "$PKG_NAME" --pkg-namespace "$PKG_NS" 2>&1; then
  echo "PASS: Duplicate install correctly rejected (non-zero exit)"
else
  echo "FAIL: Duplicate install should have returned non-zero exit code"
  exit 1
fi

echo "--- D5.2: Get non-existent resource ---"
if ! "$SAOLA" describe middleware nonexistent -n "$NS" 2>&1; then
  echo "PASS: Non-existent resource correctly returned error"
else
  echo "FAIL: Non-existent resource should have returned error"
  exit 1
fi

echo "--- D5.3: Inspect non-existent package ---"
if ! "$SAOLA" inspect nonexistent --pkg-namespace "$PKG_NS" 2>&1; then
  echo "PASS: Non-existent package correctly returned error"
else
  echo "FAIL: Non-existent package should have returned error"
  exit 1
fi

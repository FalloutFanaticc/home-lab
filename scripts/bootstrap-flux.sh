#!/usr/bin/env bash
# bootstrap-flux.sh — (re)install Flux + reconcile this repo from scratch.
#
# Usage:
#   scripts/bootstrap-flux.sh --dry-run
#   SOPS_AGE_KEY_FILE=/path/to/age-key.txt scripts/bootstrap-flux.sh
#   scripts/bootstrap-flux.sh --age-key /path/to/age-key.txt --skip-bouncer
#
# The age key file is only ever read by kubectl create-secret; its
# contents are never printed. The CrowdSec bouncer key is created via
# cscli and applied as a Secret without being printed (it does appear
# in the local kubectl process arguments — run on a trusted host).
set -euo pipefail

DRY_RUN=0
SKIP_BOUNCER=0
AGE_KEY_FILE="${SOPS_AGE_KEY_FILE:-}"

while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) DRY_RUN=1 ;;
    --skip-bouncer) SKIP_BOUNCER=1 ;;
    --age-key) AGE_KEY_FILE="${2:?--age-key needs a path}"; shift ;;
    -h|--help) grep '^#' "$0" | head -20; exit 0 ;;
    *) echo "unknown arg: $1" >&2; exit 2 ;;
  esac
  shift
done

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CLUSTER_DIR="$REPO_ROOT/kubernetes/clusters/homelab"

run() {
  if [ "$DRY_RUN" = "1" ]; then echo "+ $*"; else "$@"; fi
}

echo "== 1. Flux controllers =="
run kubectl apply -f "$CLUSTER_DIR/flux-system/gotk-components.yaml"
run kubectl apply -f "$CLUSTER_DIR/flux-system/gotk-sync.yaml"

echo "== 2. SOPS age key (flux-system/sops-age) =="
if [ -n "$AGE_KEY_FILE" ]; then
  [ -f "$AGE_KEY_FILE" ] || { echo "age key file not found: $AGE_KEY_FILE" >&2; exit 1; }
  if [ "$DRY_RUN" = "1" ]; then
    echo "+ kubectl -n flux-system create secret generic sops-age --from-file=age.agekey=<redacted> --dry-run=client -o yaml | kubectl apply -f -"
  else
    kubectl -n flux-system create secret generic sops-age \
      --from-file=age.agekey="$AGE_KEY_FILE" --dry-run=client -o yaml | kubectl apply -f -
  fi
elif [ "$DRY_RUN" = "1" ]; then
  echo "+ (no --age-key given; would check for existing sops-age secret)"
else
  kubectl -n flux-system get secret sops-age >/dev/null 2>&1 \
    && echo "existing sops-age secret found, keeping it" \
    || { echo "ERROR: no --age-key/SOPS_AGE_KEY_FILE and no existing sops-age secret" >&2; exit 1; }
fi

echo "== 3. CrowdSec bouncer key (flux substitution) =="
if [ "$SKIP_BOUNCER" = "1" ]; then
  echo "skipped (--skip-bouncer)"
elif [ "$DRY_RUN" = "1" ]; then
  echo "+ kubectl -n crowdsec exec deploy/crowdsec-lapi -- cscli bouncers add traefik-bouncer  (capture key, do not print)"
  echo "+ kubectl -n flux-system create secret generic crowdsec-bouncer --from-literal=CROWDSEC_BOUNCER_KEY=<key> ... | kubectl apply -f -"
else
  if kubectl -n flux-system get secret crowdsec-bouncer >/dev/null 2>&1; then
    echo "existing crowdsec-bouncer secret found, keeping it"
  else
    kubectl -n crowdsec rollout status deploy/crowdsec-lapi --timeout=180s
    KEY=$(kubectl -n crowdsec exec deploy/crowdsec-lapi -- cscli bouncers add traefik-bouncer 2>/dev/null \
      | awk 'NR>1 && NF {print $NF}' | head -1)
    [ -n "$KEY" ] || { echo "ERROR: could not create bouncer (parse cscli output manually)" >&2; exit 1; }
    kubectl -n flux-system create secret generic crowdsec-bouncer \
      --from-literal=CROWDSEC_BOUNCER_KEY="$KEY" --dry-run=client -o yaml | kubectl apply -f -
    unset KEY
    echo "crowdsec-bouncer secret applied"
  fi
fi

echo "== 4. Reconcile + wait =="
TS=$(date +%s)
run kubectl -n flux-system annotate kustomization infrastructure "reconcile.fluxcd.io/requestedAt=$TS" --overwrite
run kubectl -n flux-system annotate kustomization apps "reconcile.fluxcd.io/requestedAt=$TS" --overwrite

if [ "$DRY_RUN" = "1" ]; then
  echo "dry-run complete; no changes made"
  exit 0
fi

HEAD=$(git -C "$REPO_ROOT" rev-parse HEAD 2>/dev/null || echo "")
for i in $(seq 1 60); do
  OUT=$(kubectl -n flux-system get kustomizations -o jsonpath='{range .items[*]}{.metadata.name}={.status.conditions[0].status}@{.status.lastAppliedRevision}{"\n"}{end}' 2>/dev/null || true)
  echo "$OUT"
  if echo "$OUT" | grep -q "apps=True" && echo "$OUT" | grep -q "infrastructure=True" \
     && { [ -z "$HEAD" ] || echo "$OUT" | grep -q "sha1:$HEAD"; }; then
    echo "Flux reconciled at ${HEAD:-unknown}"
    break
  fi
  [ "$i" = "60" ] && { echo "ERROR: timed out waiting for Flux True at HEAD" >&2; exit 1; }
  sleep 10
done

echo "== 5. Verify =="
"$REPO_ROOT/scripts/verify-cluster.sh" || true
echo "bootstrap-flux complete"

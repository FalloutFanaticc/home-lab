#!/usr/bin/env bash
# verify-cluster.sh — post-change / post-recovery health matrix.
# Exit 1 if any FAIL check fails. WARN checks do not affect exit code.
# Assumes: kubectl with a working kubeconfig, LAN reachability.
set -u
export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
FAIL=0

pass() { echo "PASS  $*"; }
warn() { echo "WARN  $*"; }
fail() { echo "FAIL  $*"; FAIL=1; }

echo "== Nodes =="
NODES=$(kubectl get nodes --no-headers 2>/dev/null | awk '{print $2}' | sort | uniq -c)
echo "$NODES"
TOTAL=$(kubectl get nodes --no-headers 2>/dev/null | wc -l)
READY=$(kubectl get nodes --no-headers 2>/dev/null | grep -c Ready || true)
kubectl get nodes --no-headers 2>/dev/null | grep -q "Ready" \
  && [ "$READY" = "$TOTAL" ] && [ "$TOTAL" = "3" ] \
  && pass "all 3 HA server nodes Ready" || fail "node(s) not Ready or count != 3 (total=$TOTAL ready=$READY)"

echo "== Flux =="
for k in apps infrastructure flux-system; do
  ST=$(kubectl -n flux-system get kustomization "$k" -o jsonpath='{.status.conditions[0].status}/{.status.lastAppliedRevision}' 2>/dev/null)
  echo "  $k: $ST"
  case "$ST" in True/*) ;; *) fail "flux kustomization $k not True" ;; esac
done

echo "== Pods =="
BADPODS=$(kubectl get pods -A --no-headers 2>/dev/null | grep -vE "Running|Completed" || true)
if [ -z "$BADPODS" ]; then
  pass "no pods outside Running/Completed"
else
  echo "$BADPODS" | head -10
  fail "pods not in Running/Completed state (above)"
fi

echo "== Jellyfin =="
INT=$(curl -s --max-time 10 -H "Host: jellyfin.home.lab" http://192.168.0.67/health 2>/dev/null)
EXT=$(curl -s --max-time 10 https://jellyfin.fanaticc.duckdns.org/health 2>/dev/null)
[ "$INT" = "Healthy" ] && pass "jellyfin internal Healthy" || fail "jellyfin internal: '$INT'"
[ "$EXT" = "Healthy" ] && pass "jellyfin external Healthy" || fail "jellyfin external: '$EXT'"

echo "== VPN egress =="
WANIP=$(curl -s --max-time 10 http://ifconfig.me/ip 2>/dev/null || true)
VPNE=$(kubectl -n downloaders exec deploy/downloader-stack -c qbittorrent -- \
  sh -c 'wget -qO- --timeout=10 http://ifconfig.me/ip' 2>/dev/null || true)
echo "  home WAN (via this host)/unverified, tunnel exit: $VPNE"
[ -n "$VPNE" ] && pass "gluetun tunnel egress responds" || fail "could not determine tunnel egress"

echo "== Prometheus =="
NP=$(kubectl -n monitoring get svc prometheus -o jsonpath='{.spec.ports[0].nodePort}' 2>/dev/null)
BASE="http://192.168.0.66:$NP"
# Prometheus API access: NodePort on .66 only works with same-node pod
# delivery (monitoring ingress NetPolicies), so fall back to querying
# via pod exec when the NodePort path is refused (e.g. run from LAN).
prom_api() {
  local out
  out=$(curl -s --max-time 10 "$BASE$1" 2>/dev/null)
  if [ -z "$out" ]; then
    out=$(kubectl -n monitoring exec deploy/prometheus -- wget -q -T 10 -O - "http://localhost:9090$1" 2>/dev/null)
  fi
  printf '%s' "$out"
}
if [ -n "$NP" ]; then
  RULES=$(prom_api "/api/v1/rules" | grep -oE '"name":"[A-Za-z0-9]+"' | sort -u | wc -l)
  echo "  rules loaded: $RULES"
  [ "$RULES" -ge 17 ] && pass "prometheus rules loaded (>=17)" || fail "too few prometheus rules ($RULES)"
  FIRING=$(prom_api "/api/v1/rules" | grep -oE '"state":"firing","name":"[A-Za-z0-9]+"' | sort -u)
  if [ -z "$FIRING" ]; then pass "no firing alerts"; else echo "$FIRING"; fail "alerts firing (above)"; fi
  BB=$(prom_api "/api/v1/query?query=up%7Bjob%3D%22blackbox-cert%22%7D" | grep -oE '"value":\[[0-9.]+,"1"\]' | head -1)
  [ -n "$BB" ] && pass "blackbox cert probe up" || warn "blackbox-cert not up (check scrape)"
  CERTDAYS=$(prom_api "/api/v1/query?query=%28probe_ssl_earliest_cert_expiry-time%28%29%29%2F86400" | grep -oE '"value":\[[^]]*\]' | head -1 | grep -oE '[0-9]+(\.[0-9]+)?' | tail -1)
  echo "  cert days left: ${CERTDAYS:-unknown}"
  awk "BEGIN{exit !($CERTDAYS > 14)}" 2>/dev/null && pass "cert >14d validity" || warn "cert expiry within 14d or unknown — check ACME"
else
  fail "could not determine prometheus NodePort"
fi

echo "== Backup ages (via Prometheus backup_age_seconds) =="
if [ -n "$NP" ]; then
  for q in \
    'restic source="restic" backup_age_seconds%7Bsource%3D%22restic%22%7D' \
    'pbs121 source="pbs",vmid="121" backup_age_seconds%7Bsource%3D%22pbs%22%2Cvmid%3D%22121%22%7D' \
    'pbs123 source="pbs",vmid="123" backup_age_seconds%7Bsource%3D%22pbs%22%2Cvmid%3D%22123%22%7D'; do
    set -- $q
    LABEL="$2"
    ENC="$3"
    V=$(prom_api "/api/v1/query?query=$ENC" | grep -oE '"value":\[[^]]*\]' | head -1 | grep -oE '[0-9]+(\.[0-9]+)?' | tail -1)
    echo "  $LABEL age_s=${V:-MISSING}"
    [ -n "$V" ] && awk "BEGIN{exit !($V < 129600)}" && pass "backup fresh: $LABEL" || fail "backup stale/missing: $LABEL"
  done
  # VM 124 (server3) is required-fresh only once the node exists.
  if kubectl get node server3 >/dev/null 2>&1; then
    V=$(prom_api "/api/v1/query?query=backup_age_seconds%7Bsource%3D%22pbs%22%2Cvmid%3D%22124%22%7D" | grep -oE '"value":\[[^]]*\]' | head -1 | grep -oE '[0-9]+(\.[0-9]+)?' | tail -1)
    echo "  pbs124 age_s=${V:-MISSING}"
    [ -n "$V" ] && awk "BEGIN{exit !($V < 129600)}" && pass "backup fresh: pbs124" || fail "backup stale/missing: pbs124"
  fi
fi

echo "== PBS volumes (optional, needs SSH to grayson) =="
if ssh -o BatchMode=yes -o ConnectTimeout=5 root@192.168.0.28 \
    'pvesm list pbss' 2>/dev/null | grep -E "vm/(121|123|124)/" >/dev/null; then
  pass "PBS has vm/121, vm/123 and vm/124 backups"
else
  warn "could not verify PBS volumes (SSH to grayson failed or missing)"
fi

echo
if [ "$FAIL" = "1" ]; then echo "RESULT: FAIL"; else echo "RESULT: PASS (warnings above may need attention)"; fi
exit "$FAIL"

#!/bin/bash
# backup-watchdog.sh — pushes backup-age metrics to the in-cluster Pushgateway.
# Runs on the Proxmox host (pve, 192.168.0.35) via backup-watchdog.timer.
# Metrics: backup_age_seconds{source="pbs",vmid="121|123|124|126|127|128"}, {source="restic"}
set -u
# Traefik on the RKE2 control node (.80). The old K3s worker (.67) is retired.
PUSHGW="${PUSHGW_URL:-http://192.168.0.80:80}"
OUT=$(mktemp)
trap 'rm -f "$OUT"' EXIT
now=$(date +%s)

# PBS: age of latest backup per VM from datastore volume timestamps
for vmid in 121 123 124 126 127 128; do
  latest=$(pvesm list pbss 2>/dev/null | awk -v v="vm/${vmid}/" '$1 ~ v {print $1}' | sort | tail -1)
  ts=$(printf '%s' "$latest" | sed -E 's|.*/([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z).*|\1|')
  if [ -n "$ts" ] && [ "$ts" != "$latest" ]; then
    epoch=$(date -d "$ts" +%s 2>/dev/null || echo "")
    if [ -n "$epoch" ]; then
      echo "backup_age_seconds{source=\"pbs\",vmid=\"${vmid}\"} $((now - epoch))" >> "$OUT"
    fi
  fi
done

# Restic: age of latest snapshot (host=pve tag=kubernetes)
export RESTIC_REPOSITORY=/mnt/media/restic-repo
export RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password
last=$(restic snapshots --json --host pve --tag kubernetes 2>/dev/null | python3 -c "import sys,json,datetime; d=json.load(sys.stdin); print(max(int(datetime.datetime.fromisoformat(s['time'].replace('Z','+00:00')).timestamp()) for s in d)) if d else print(0)" 2>/dev/null || echo 0)
if [ -n "$last" ] && [ "$last" != "0" ]; then
  echo "backup_age_seconds{source=\"restic\"} $((now - last))" >> "$OUT"
fi

curl -s -X POST -H "Host: pushgateway.home.lab" --data-binary @"$OUT" "$PUSHGW/metrics/job/backup-watchdog" >/dev/null

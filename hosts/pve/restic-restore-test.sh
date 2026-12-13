#!/usr/bin/env bash
# restic-restore-test.sh — weekly automated restore verification.
# Picks a small file from the latest Restic snapshot, restores it to a
# temp dir, and compares SHA-256 with the live file. Pushes
# backup_restore_test_timestamp{source="restic"} and
# backup_restore_test_success{source="restic"} to the in-cluster
# Pushgateway (via Traefik, same path as backup-watchdog).
set -u
PUSHGW="${PUSHGW_URL:-http://192.168.0.67:80}"
export RESTIC_REPOSITORY=/mnt/media/restic-repo
export RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

push_metrics() {
  local success="$1"
  local now
  now=$(date +%s)
  {
    echo "backup_restore_test_timestamp{source=\"restic\"} $now"
    echo "backup_restore_test_success{source=\"restic\"} $success"
  } | curl -s -X POST -H "Host: pushgateway.home.lab" --data-binary @- \
      "$PUSHGW/metrics/job/backup-restore-test" >/dev/null
}

# Find a candidate file (1KB..512KB, regular file) in the books subtree
# of the latest snapshot that still exists live on this host.
restic ls --json latest /mnt/media/kubernetes/media/books > "$TMP/ls.json" 2>/dev/null
FILE=$(python3 - "$TMP/ls.json" <<'PY'
import json, os, sys
best = ""
for line in open(sys.argv[1]):
    line = line.strip()
    if not line.startswith("{"):
        continue
    try:
        node = json.loads(line)
    except Exception:
        continue
    if node.get("struct_type") != "node" or node.get("type") != "file":
        continue
    size = node.get("size", 0)
    path = node.get("path", "")
    if 1024 <= size <= 524288 and path and os.path.isfile(path):
        best = path
        break
print(best)
PY
)

if [ -z "$FILE" ]; then
  echo "FAIL: no candidate file found in latest snapshot"
  push_metrics 0
  exit 1
fi

mkdir -p "$TMP/restore"
if ! restic restore latest --target "$TMP/restore" --include "$FILE" >/dev/null 2>&1; then
  echo "FAIL: restic restore failed for $FILE"
  push_metrics 0
  exit 1
fi

LIVE_SHA=$(sha256sum "$FILE" | awk '{print $1}')
RESTORED_SHA=$(sha256sum "$TMP/restore$FILE" | awk '{print $1}')
if [ "$LIVE_SHA" != "$RESTORED_SHA" ]; then
  echo "FAIL: hash mismatch for $FILE (live=$LIVE_SHA restored=$RESTORED_SHA)"
  push_metrics 0
  exit 1
fi

echo "PASS: restored $FILE hash-identical ($LIVE_SHA)"
push_metrics 1

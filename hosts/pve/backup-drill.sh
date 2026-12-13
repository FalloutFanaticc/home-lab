#!/usr/bin/env bash
# backup-drill.sh <VMID> — PBS isolated restore drill.
# Restores the latest PBS backup of the VM to throwaway VMID 999
# (NIC + any GPU passthrough detached), boots it, verifies the guest
# agent responds, then destroys the clone. Refuses to run if VMID 999
# already exists. Pushes backup_restore_test_* metrics (source="pbs").
set -u
VMID="${1:?usage: backup-drill.sh <VMID>}"
PUSHGW="${PUSHGW_URL:-http://192.168.0.67:80}"
CLONE=999
STARTED=0

push_metrics() {
  local success="$1"
  local now
  now=$(date +%s)
  {
    echo "backup_restore_test_timestamp{source=\"pbs\",vmid=\"${VMID}\"} $now"
    echo "backup_restore_test_success{source=\"pbs\",vmid=\"${VMID}\"} $success"
  } | curl -s -X POST -H "Host: pushgateway.home.lab" --data-binary @- \
      "$PUSHGW/metrics/job/backup-drill" >/dev/null
}

cleanup() {
  if [ "$STARTED" = "1" ]; then
    qm stop "$CLONE" --timeout 60 >/dev/null 2>&1
    qm destroy "$CLONE" >/dev/null 2>&1
  fi
}
trap cleanup EXIT

if qm status "$CLONE" >/dev/null 2>&1; then
  echo "FAIL: VMID $CLONE already exists — refusing to drill"
  push_metrics 0
  exit 1
fi

LATEST=$(pvesm list pbss 2>/dev/null | awk -v v="vm/${VMID}/" '$1 ~ v {print $1}' | sort | tail -1)
if [ -z "$LATEST" ]; then
  echo "FAIL: no PBS backup found for VM $VMID"
  push_metrics 0
  exit 1
fi
echo "drilling $LATEST -> VM $CLONE"

if ! qmrestore "$LATEST" "$CLONE" --storage local-lvm >/dev/null 2>&1; then
  echo "FAIL: qmrestore failed"
  push_metrics 0
  exit 1
fi
STARTED=1

# Memory guard: both hypervisors have only ~11Gi RAM. Running an
# 8GiB clone next to production caused a host OOM that killed the
# PRODUCTION control VM on grayson (2026-12-13 incident). Cap the
# clone's RAM to fit host-available memory with 1GiB headroom, and
# refuse the drill if even 2GiB is not available.
GUEST_MEM=$(qm config "$VMID" | awk -F': ' '/^memory:/{print $2}')
AVAIL_MB=$(( $(awk '/MemAvailable/{print $2}' /proc/meminfo) / 1024 ))
CLONE_MEM=$GUEST_MEM
CAP=$(( AVAIL_MB - 1024 ))
[ "$CAP" -lt "$CLONE_MEM" ] && CLONE_MEM=$CAP
if [ "$CLONE_MEM" -lt 2048 ]; then
  echo "FAIL: insufficient host memory for drill (avail=${AVAIL_MB}MiB, need >=3072MiB)"
  push_metrics 0
  exit 1
fi
if [ "$CLONE_MEM" != "$GUEST_MEM" ]; then
  echo "capping clone memory ${GUEST_MEM}MiB -> ${CLONE_MEM}MiB (host MemAvailable ${AVAIL_MB}MiB)"
  qm set "$CLONE" -memory "$CLONE_MEM" >/dev/null 2>&1 || true
fi

qm set "$CLONE" -delete net0 >/dev/null 2>&1 || true
qm set "$CLONE" -delete hostpci0 >/dev/null 2>&1 || true

if ! qm start "$CLONE" >/dev/null 2>&1; then
  echo "FAIL: clone failed to start"
  push_metrics 0
  exit 1
fi

# Poll guest agent for up to ~3 minutes.
OK=0
for i in $(seq 1 36); do
  if timeout 10 qm agent "$CLONE" ping >/dev/null 2>&1; then
    OK=1
    break
  fi
  sleep 5
done

if [ "$OK" != "1" ]; then
  echo "FAIL: guest agent never responded on clone"
  push_metrics 0
  exit 1
fi

OSINFO=$(timeout 15 qm agent "$CLONE" get-osinfo 2>/dev/null | head -c 200)
echo "PASS: clone booted, agent responded: $OSINFO"
push_metrics 1

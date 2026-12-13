#!/usr/bin/env bash
# restore-restic.sh — guarded Restic restore for PVC data.
#
# Usage:
#   scripts/restore-restic.sh <snapshot|latest> <target-dir> [--include PATH] [--force]
#
# Safety: refuses a non-empty target dir unless --force. Restores run
# on the hypervisor where the repository lives (default target host
# root@192.168.0.35) unless --local is given. The repository password
# file is read on the target host only; nothing secret is printed.
set -euo pipefail

SNAPSHOT=""
TARGET=""
INCLUDE=""
FORCE=0
LOCAL=0
HOST="${RESTIC_HOST:-root@192.168.0.35}"

while [ $# -gt 0 ]; do
  case "$1" in
    --include) INCLUDE="${2:?--include needs a path}"; shift ;;
    --force) FORCE=1 ;;
    --local) LOCAL=1 ;;
    --host) HOST="${2:?--host needs a value}"; shift ;;
    -h|--help) grep '^#' "$0" | head -12; exit 0 ;;
    *)
      if [ -z "$SNAPSHOT" ]; then SNAPSHOT="$1";
      elif [ -z "$TARGET" ]; then TARGET="$1";
      else echo "unexpected arg: $1" >&2; exit 2; fi ;;
  esac
  shift
done

[ -n "$SNAPSHOT" ] && [ -n "$TARGET" ] || {
  echo "usage: restore-restic.sh <snapshot|latest> <target-dir> [--include PATH] [--force] [--local] [--host H]" >&2
  exit 2
}

run_remote() {
  local cmd="$1"
  if [ "$LOCAL" = "1" ]; then
    bash -c "$cmd"
  else
    ssh -o BatchMode=yes "$HOST" "$cmd"
  fi
}

# Safety check on the target host: target must be absent or empty.
if [ "$FORCE" != "1" ]; then
  EMPTY=$(run_remote "test ! -e '$TARGET' || [ -z \"\$(ls -A '$TARGET' 2>/dev/null)\" ]; echo \$?")
  [ "$EMPTY" = "0" ] || {
    echo "ERROR: target '$TARGET' exists and is not empty (use --force to override)" >&2
    exit 1
  }
fi

INCLUDE_ARG=""
[ -n "$INCLUDE" ] && INCLUDE_ARG="--include '$INCLUDE'"

echo "Snapshot: $SNAPSHOT  Target: $TARGET  Include: ${INCLUDE:-<all>}  Host: $([ "$LOCAL" = "1" ] && echo local || echo "$HOST")"
run_remote "export RESTIC_REPOSITORY=/mnt/media/restic-repo RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password; restic snapshots --host pve --tag kubernetes | tail -8"
echo "--- restoring (this can take a while for large trees) ---"
run_remote "export RESTIC_REPOSITORY=/mnt/media/restic-repo RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password; restic restore '$SNAPSHOT' --target '$TARGET' $INCLUDE_ARG"
echo "restore complete: $TARGET"
echo "Next: copy restored tree into place deliberately (paths restore under \$TARGET/mnt/media/kubernetes/...), then run scripts/verify-cluster.sh"

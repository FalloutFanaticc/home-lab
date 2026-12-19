# PBS backup & recovery

> **Current state (2026-12-18):** a verified copy of the PBS datastore now exists at `/mnt/media/pbs-backup/datastore.tar` (118G) with `pbs-config.tar` and `snapshot-manifest.txt`. The Restic repo is `/mnt/media/restic-k8s` (media excluded). DNS on `.42` is **pihole** (with unbound on `.24`), not AdGuard; NPMplus CT 107 is retired and pending decommission.

Backup systems in this homelab (see `docs/audits/storage-remediation.md` for the full storage picture):

- **Proxmox Backup Server** — CT 100 `proxmox-backup-server` on grayson (`192.168.0.28`), static IP `192.168.0.25`, datastore `pbss`. Nightly vzdump job (`/etc/pve/jobs.cfg`, cluster-shared): 21:00, snapshot mode, zstd, keep-daily=4 / keep-last=7 / keep-monthly=6. Includes VM 121 (control) and VM 123 (worker) plus CTs 101–116.
- **Restic** — daily 03:30 systemd service on pve (`.35`) backing up `/mnt/media/kubernetes` (k8s PVC data on the media disk) to `/mnt/media/restic-repo` **on the same disk**, retention 7d/4w/6m via `ExecStartPost` forget+prune. Excludes `media/downloads/qbittorrent` (re-downloadable seeding copies) since 2026-12-12. Repository password file: `/root/.config/restic/media-repo-password` on pve (keep an off-host copy in the owner's password manager — without it the repo is unrecoverable).

## If the pve hypervisor (.35) dies

PBS and the control plane (VM 121) live on grayson and survive. Only VM 123 (worker) and CT101-era guests are lost.

1. On grayson: `pvesm list pbss` — confirm the latest `backup/vm/123/…` volume.
2. Restore: `qmrestore pbss:backup/vm/123/<latest> 123 --storage local-lvm` (recreates VM 123 with its passthrough config; if restoring in place after host rebuild, same VMID/MAC/IP apply automatically).
3. `qm start 123`. The worker rejoins K3s with the token baked into its disk; verify `kubectl get nodes` on control shows worker Ready and pods recover.
4. Media disk (`/dev/sdb1`) must be reattached/mounted on the new host at `/mnt/media` with the bind mounts from `/mnt/media/kubernetes/media/*` restored (see `hosts/pve/README.md` notes in the audit doc), exports re-declared in `/etc/exports`, NFS server service enabled — the restored VM 123 expects the NFS server at `192.168.0.35` (update StorageClass/server IP in Git if the host IP changes).

## If grayson (.28) dies

Control plane (VM 121), PBS (CT 100), NPMplus (CT 107), AdGuard/DNS (CT 113 unbound, CT 104 pihole), and most services are lost together. This is the catastrophic case:

1. Rebuild a hypervisor, restore CT 100 (PBS) first from any local copy — **there is none**: CT 100 is not in the vzdump job (a PBS cannot back itself up to itself). Mitigation to implement: nightly `proxmox-backup-client`/second datastore copy of CT 100 to the media disk, or accept PBS loss.
2. Without PBS, fall back to the Restic repository on the media disk (if the disk survives): mount it, `restic restore` the latest kubernetes snapshot for PVC data, rebuild control VM 121 from the NixOS flake in Git, re-bootstrap Flux (see `flux-bootstrap-recovery.md`), restore VM 123 from the same Restic tree’s VM disk images if present (vzdump archives are on PBS only — VM disks themselves are **not** in Restic; only their Kubernetes data is). Expect to reinstall worker/control VMs from NixOS + Git and re-import media from libraries.
3. Rebuild NPMplus/AdGuard/CT services from their own backups or rebuild (configs are not in Git — see `public-edge.md`).

## Restore test (last performed 2026-12-12)

VM 123 backup restored to a throwaway VMID with NIC and GPU passthrough detached (both conflict with production), booted to `running`, then destroyed. (Guest-agent channel has since been enabled on VM 123 — `agent: enabled=1`, ping/get-osinfo verified 2026-12-13 — so PBS snapshots of 123 now get fs-freeze/thaw like 121.)

VM 121 backup (2026-12-13T00:22:48Z, 34.3 GB) restored the same way to VMID 999 on grayson: NIC deleted before first boot, `qm agent 999 ping` + `get-osinfo` OK (NixOS guest), clone destroyed. Restic file-level restore also verified: single file from the latest kubernetes snapshot restored with matching SHA-256.

## Routine verification (automated)

Timers installed on the hypervisors (units in `hosts/pve/` in Git):

- **Freshness:** `backup-watchdog.timer` (pve, 30m) → `backup_age_seconds` → `BackupAge*` alerts.
- **Restic integrity:** `restic-check.timer` (pve, weekly Sun 03:00) runs `restic check`.
- **Restic restore test:** `restic-restore-test.timer` (pve, weekly Sun 04:30) restores one small file from the latest snapshot and SHA-256-compares it with the live file, pushing `backup_restore_test_*` → `BackupRestoreTestFailed/TooOld` alerts.
- **PBS restore drills:** `backup-drill-123.timer` (pve) and `backup-drill-121.timer` (grayson), monthly first Sunday — restore latest backup to VMID 999 (NIC/passthrough detached), boot + guest-agent ping, destroy clone, push the same metrics. Inaugural manual runs passed for both VMs (2026-12-13, ~5–6 min each).

Manual equivalents anytime:

```bash
# on pve (192.168.0.35)
systemctl start backup-watchdog.service        # push fresh ages to Pushgateway
curl -s -H "Host: pushgateway.home.lab" http://192.168.0.67:80/metrics/job/backup-watchdog | grep backup_age
/usr/local/sbin/restic-restore-test.sh          # one-shot restore verification
/usr/local/sbin/backup-drill.sh 123             # one-shot PBS drill (VM 121 on grayson)
export RESTIC_REPOSITORY=/mnt/media/restic-repo RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password
restic check                                    # metadata integrity (fast)
restic snapshots --compact                      # retention overview
restic forget --host pve --tag kubernetes --keep-daily 7 --keep-weekly 4 --keep-monthly 6 --prune --dry-run
```

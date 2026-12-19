# Backup strategy

> **Current state (2026-12-18):** the Restic repository is now `/mnt/media/restic-k8s` (3.1G, media excluded, snapshot `ad3fa092`, `restic check` clean). The old `/mnt/media/restic-repo` was removed after its data was verified. See `docs/runbooks/rhel-migration-readiness.md`.

Git preserves declarative configuration; it does not protect application databases, PVC contents, media, or other mutable state.

## Current Restic job

The currently configured Restic job backs up `/mnt/media/kubernetes` to a Restic repository at `/mnt/media/restic-repo` on the same Proxmox storage device.

- Schedule: daily at 03:30.
- Retention: 7 daily, 4 weekly, and 6 monthly snapshots.
- Password file: provisioned locally at `/root/.config/restic/media-repo-password`.
- Verification: a repository check and a sample restore have previously succeeded.

This is a useful logical recovery copy, but it is **not an independent backup**. A failure of the disk or host holding both the source and repository can destroy both. Do not describe the current arrangement as full disaster recovery.

## Known coverage gap

The recorded backup scope is `/mnt/media/kubernetes`. It does not establish that all Kubernetes PVCs, databases, application uploads, Proxmox VM disks, or media data are protected. Database dumps and application-consistent backups are still needed.

## Required next steps

1. Inventory all stateful workloads, PVCs, databases, and host data.
2. Add application-consistent database dumps and verify their inclusion.
3. Add a backup destination independent of the source disk and host, preferably off-site.
4. Keep repository passwords and encryption recovery material outside Git and the Nix store.
5. Test restoring the K3s datastore, PVCs, databases, and representative application data.
6. Record restore results, recovery point, recovery time, and uncovered data.

Do not delete, reinitialize, or prune the existing repository while improving the backup design.

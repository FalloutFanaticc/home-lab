# Restic

> **Current state (2026-12-18):** repository path is `/mnt/media/restic-k8s`; media is excluded; password file unchanged. The old `/mnt/media/restic-repo` was deleted. See `docs/runbooks/rhel-migration-readiness.md`.

Restic is currently used to back up the Kubernetes data directory from the Proxmox storage host.

## Recorded configuration

- Source: `/mnt/media/kubernetes`.
- Repository: `/mnt/media/restic-repo`.
- Password file: `/root/.config/restic/media-repo-password`.
- Schedule: daily at 03:30.
- Retention: 7 daily, 4 weekly, and 6 monthly snapshots.

The source and repository are on the same physical storage device. This does not protect against disk or host failure. Add an independent destination before treating this as a complete backup system.

## Credential handling

Provision repository passwords and SSH private keys locally, with restrictive ownership and permissions. Never commit them, place them in a flake source path, or bake them into a Nix store derivation.

Before changing repository credentials or retention, verify repository access and perform a restore test. Do not delete or reinitialize an existing repository as part of routine maintenance.

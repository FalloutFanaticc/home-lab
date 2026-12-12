# Proxmox host (pve) configuration files

Systemd units/drop-ins for the Proxmox hypervisor host, kept here for
reproducibility. These are **not** managed by Flux/Kubernetes; apply
manually on the host (`192.168.0.35`):

```bash
install -D -m644 hosts/pve/restic-kubernetes-backup.service.d/exclude-qbittorrent.conf \
  /etc/systemd/system/restic-kubernetes-backup.service.d/exclude-qbittorrent.conf
systemctl daemon-reload
systemctl show restic-kubernetes-backup.service -p ExecStart   # verify exclusion present
```

Files:

- `restic-kubernetes-backup.service.d/exclude-qbittorrent.conf` —
  excludes the re-downloadable qBittorrent seeding-copy tree
  (`media/downloads/qbittorrent` as traversed from the backup source
  `/mnt/media/kubernetes`) from Restic backups. Libraries, downloads/slskd,
  config PVCs, and all other persistent data remain backed up. Existing
  snapshots are untouched; the exclusion applies to future runs only.
  Recovery implication: seeding/download copies are no longer protected —
  loss of the disk means re-downloading those torrents (library copies
  imported by *arr are backed up normally).

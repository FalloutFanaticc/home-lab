# Tdarr (transcoding)

**Definition:** [Tdarr](http://tdarr.home.lab) is a distributed transcode automation suite for media libraries.
**Use:** re-encode files to save space or fix compatibility, using hardware encoding.

Group 5 of the media migration: transcode automation for the media libraries, with hardware encoding.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Tdarr | `ghcr.io/haveagitgat/tdarr@sha256:45742f…` | `tdarr:8265` (web), `tdarr:8266` (server), `tdarr.home.lab` | `tdarr-config` (5Gi) |

The single container runs both the Tdarr server and a node (`serverURL` is self-contained in the copied node config). Ports: web UI `8265`, server API `8266` (the Homepage widget uses `8266`).

## Storage

`tdarr-config` uses the node-local `local-path` StorageClass (RWO, 5Gi), pinned to `worker`. The copied Docker appdata tree (`configs/`, `logs/`, `server/`) is mounted with `subPath` mounts at `/app/configs`, `/app/logs`, `/app/server`. Media mounts reuse the shared `media-data` PVC: the whole share at `/media` (rw, as before) and `tdarr-temp` at `/temp`. The old `/opt/transcode` directory was empty and is an `emptyDir` now.

Config was copied from the stopped Docker container (`/opt/appdata/tdarr`, ~300M, 7,224 files) through the NFS media share into the volume; file counts match the staging copy exactly. Note: copying must be done while Tdarr is stopped; its server database lives under `server/`.

Add this PVC to the backup plan: it is not protected by NFS replication.

## Hardware transcoding

Same GPU path as Jellyfin (see `../jellyfin/README.md`): Proxmox VM 123 passes through the Intel iGPU (`hostpci0: 0000:00:02.0,pcie=1`, `machine: q35`), the pod mounts `/dev/dri` via `hostPath`, and the container runs `privileged: true` because the container device cgroup otherwise blocks `/dev/dri` access ("No VA display found"). The worker kernel also needed the i915 firmware copied in (see the Jellyfin runbook); with GuC/HuC firmware present, `h264_vaapi` encodes work in this pod (verified with an ffmpeg VAAPI test encode). Intel VAAPI drivers (`iHD_drv_video.so`) are present in the image.

## Validation (2026-12-11)

- Pod `1/1` on `worker`, 0 restarts; web UI returns `200` at `tdarr.home.lab` (a `503` during the first readiness window was startup propagation).
- `/dev/dri/renderD128` visible in the container; ffmpeg `h264_vaapi` test encode succeeds.
- Startup logs show the scanner/encoder tests passing (FFprobe, Exiftool, Mediainfo, CCExtractor) with no errors.

The old Docker container remains stopped on CT101 with its appdata untouched as a rollback copy.

## Secrets

No application secrets are stored in Git. Tdarr's server database and node config remain in the config PVC copied from the old host. Do not commit the config directory or database dumps.

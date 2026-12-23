# Speedtest Tracker

**Purpose:** scheduled internet speed tests with history charts (download,
upload, latency) and a web UI. Runs an hourly Ookla speedtest and prunes
results older than 30 days.

## Components

- `speedtest-tracker` Deployment (linuxserver image, port 80) with a 1Gi
  `local-path` PVC at `/config` (SQLite database + app data).
- Web UI: `https://speedtest.home.lab` (also `speedtest.homelab`).
- Homepage tile under Monitoring with an HTTP site monitor.

## Configuration

- `APP_KEY` comes from the SOPS-encrypted `speedtest-tracker-secrets` Secret.
- `SPEEDTEST_SCHEDULE=0 * * * *` (hourly), `PRUNE_RESULTS_OLDER_THAN=30`.
- Everything else is configured in the web UI (admin account, notification
  channels, Ookla server selection).

## Notes

- First boot creates the admin account; check the pod logs for the initial
  credentials and change them in the UI.
- Data lives on the PVC only; it is not in the Git repo.

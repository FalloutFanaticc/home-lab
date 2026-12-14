# Homelab dashboard (Steam Deck built-in display)

Full-screen, read-only terminal dashboard for the Steam Deck's built-in
display. Three-server K3s HA + three Proxmox hosts, at a glance. Runs as
an unprivileged systemd service owning tty1 — it is **not** a login shell
and **not** a boot dependency (nothing `Requires` it; `Restart=always`
only restarts the dashboard itself).

## What it shows

- Header: per-source (PVE/K8s) last-success timestamps; **STALE** in red
  with an age when an API is unreachable or silent >60s.
- **etcd: UNVERIFIED** always — a "3/3 servers Ready" proxy is shown next
  to it, but member health is never claimed unless directly checked.
- Overview: PVE quorum + node count, K8s servers Ready, Flux status;
  all three Proxmox nodes with CPU/RAM/disk bars, uptime, hourly network
  sparklines; VM/CT running counts + stopped list; pod/deployment health,
  warning events, recent PVE task failures + journal errors.
- Pages (Tab / arrow keys / number keys 1-5): Overview, Nodes (storage,
  RRD detail), Guests (all VMs/CTs), Kubernetes (nodes, bad pods,
  deployments, Flux Kustomizations/HelmReleases, warning events),
  Errors (PVE tasks, K8s events, local journal).
- Footer: `F2..F6` = normal Proxmox shell logins (getty on tty2-6);
  `r` refresh; `?` help.

## Read-only security model

- **PVE**: user `dashboard@pve`, token `!monitor` (privsep), role
  **PVEAuditor** on `/` (user ACL *and* token ACL — both required on
  PVE 9.3 for Sys.Audit endpoints like `/cluster/status` and
  `/nodes/{n}/status`). GETs only; `POST status/start` returns 403.
- **K8s**: ServiceAccount `homelab-dashboard/dashboard-reader` with
  get/list/watch on nodes, pods, events, deployments and Flux CRs via
  `kubernetes/infrastructure/dashboard/rbac.yaml` (Flux-managed).
  **No Secrets access and no write verbs** — `kubectl auth can-i list
  secrets --as=system:serviceaccount:homelab-dashboard:dashboard-reader`
  = no. `kubectl auth can-i get nodes` = yes.
- Tokens are root-only files in `/etc/homelab-dashboard/` (0600), exposed
  to the service as systemd credentials (`$CREDENTIALS_DIRECTORY`,
  0440 root:dash); no secret is in Git, the binary, or the Nix store.
  Cluster CAs pinned. If exposed, rotate on PVE/K8s and replace the files.
- Sandbox: `User=dash` (shell `/usr/sbin/nologin`), `NoNewPrivileges`,
  `ProtectSystem=strict`, `PrivateTmp`, empty capability set, journal
  group only for local error reading. No listening ports; no management
  interfaces exposed.

## Layout / installed files (steamdeck 192.168.0.74)

- Binary: `/usr/local/lib/homelab-dashboard/dashboard` (static Go,
  CGO disabled). Built from this directory with
  `CGO_ENABLED=0 go build -trimpath -o dashboard .` (Go ≥1.23).
- Config: `hosts/steamdeck/dashboard.conf` →
  `/etc/homelab-dashboard/dashboard.conf` (base URLs tried in order for
  failover; poll interval 5s).
- Service: `hosts/steamdeck/homelab-dashboard.service` →
  `/etc/systemd/system/`; `getty@tty1` disabled/stopped, tty2-6 untouched.
- Console: 160x50, Fixed 8x16 font (from Phase 0). On `TERM=linux` the
  TUI uses an ASCII charset (box-drawing glyphs are absent in the VT font).
- Steamdeck controls: Phase 0 confirmed a full HID keyboard interface
  (arrows/Enter/Esc/Tab/F-keys) plus a joystick interface; run
  `bench-input.py` from tty2 to confirm which physical presses emit
  which keys in the current mode — the TUI itself is keyboard-first.

## Verification (2026-12-13)

- `go vet` + `go test ./...` pass (fixture HTTP servers for both APIs).
- Live `--once` frame from steamdeck shows all PVE/K8s data with correct
  sources and etcd UNVERIFIED.
- `kill -9` dashboard PID → systemd restarted it within seconds, data
  reloaded; `chvt 2` gives a normal login prompt, `chvt 1` returns to
  dashboard; bad-token test shows red STALE header without crash-loop.
- Host reboot → dashboard autostarts on tty1; VM 124 autostarts, all
  three K3s servers Ready again (VM 123 needed a manual start after an
  unrelated OOM on pve during the reboot window).

## Rollback

```bash
systemctl disable --now homelab-dashboard
systemctl enable --now getty@tty1
# files: /etc/homelab-dashboard, /usr/local/lib/homelab-dashboard,
#        /etc/systemd/system/homelab-dashboard.service, user `dash`
# K8s identity: kubernetes/infrastructure/dashboard (Flux removes it)
# PVE identity: pveum user delete dashboard@pve
```

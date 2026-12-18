# steamdeck Proxmox host (192.168.0.74)

Steam Deck hardware running Proxmox VE 9.3.1, third cluster member
(quorum 3/3). Currently hosts VM 124 (server3, K3s server).

## Display

A single-purpose **Grafana kiosk** runs on tty1: cage (tiny wlroots
Wayland compositor) + Chromium in `--kiosk` mode pointing only at
`http://grafana-kiosk.home.lab/` (a forward-auth-exempt, read-only route;
the main `grafana.home.lab` is behind Authentik SSO). The panel's native 800x1280 portrait output is rotated 270° to a
landscape 1280x800 area after every start.

- Service: `hosts/steamdeck/homelab-control-center.service` →
  `/etc/systemd/system/`
- Account: `kiosk` (unprivileged, shell `/usr/sbin/nologin`, groups
  video/input/render). No root autologin.
- `seatd` provides non-root VT/DRM access for cage; `wlr-randr` applies
  rotation. No desktop, window manager, X11 session, or web terminal.
- tty2 and tty3 are normal Proxmox getty logins; `Ctrl+Alt+F2/F3` reach
  them, `Ctrl+Alt+F1` returns to Grafana.
- `Restart=always` recovers a crashed browser; the unit is not required
  by Proxmox boot.

Rollback: `systemctl disable --now homelab-control-center`; restore any
previous tty1 dashboard service if desired. No cluster/K3s/firewall/NFS/
PBS/secret configuration is involved.

## Hardening (unchanged)

SSH key-only (`hosts/ssh/10-hardening.conf`), sleep/suspend/hibernate
targets masked (`99-no-suspend.conf`, `99-no-sleep.conf`), firewall rules
from `hosts/firewall/`. Do not change these for the kiosk.

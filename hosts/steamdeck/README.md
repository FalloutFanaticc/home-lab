# steamdeck Proxmox host (192.168.0.74)

Steam Deck hardware running Proxmox VE 9.3.1, third cluster member
(joined 2026-12-13, quorum 3/3 with grayson + pve). Hosts VM 124
(`server3`, K3s server). ~148 GiB local-lvm; VM 124 uses 4 GiB RAM —
host has ~9.6 GiB available headroom, no memory pressure expected.

## Hardening applied 2026-12-13 (Phase 1 of the K3s/steamdeck build)

- **SSH**: `hosts/ssh/10-hardening.conf` installed at
  `/etc/ssh/sshd_config.d/10-hardening.conf` (same drop-in as grayson
  + pve): key-only root, password auth off, MaxAuthTries 3. Verified:
  new key login works, password auth rejected (`Permission denied
  (publickey)`), `sshd -T` shows effective values. Pre-change backup:
  `/root/ssh-backup-20261213-170940` on the host.
- **No suspend**: `99-no-suspend.conf` →
  `/etc/systemd/logind.conf.d/` (lid/power/hibernate keys and idle
  action ignored) and `99-no-sleep.conf` →
  `/etc/systemd/sleep.conf.d/` (all sleep allowed-types off), plus
  `systemctl mask` on sleep/suspend/hibernate/hybrid-sleep/
  suspend-then-hibernate targets (all show `masked`). Pre-change
  backup: `/root/power-backup-20261213-170940`.
- Battery was 82% and charging on AC at apply time; no
  `charge_control_end_threshold` sysfs attribute exists on this
  hardware/firmware, so charge limiting would be a firmware/BIOS
  setting — check in Steam Deck BIOS if battery longevity matters.
  Keep the Deck on AC power permanently.

## Operational notes

- Wired networking only: `nic0` (via dock) is UP on vmbr0; `wlo1`
  (Wi-Fi) is DOWN and unconfigured in PVE. If the dock/cable drops,
  the host leaves the cluster — keep the wired link secured.
- Still stock (tracked in `docs/audits/proxmox-host-security-audit.md`,
  to align with the other hosts): no fail2ban/unattended-upgrades,
  root `authorized_keys` has the same copied key set as grayson/pve
  (including stale `drill-extract`), rpcbind listening (other hosts
  have it too; the Phase 4 host firewall restricts sources).
- Mixed-version cluster: steamdeck runs PVE 9.3.1/kernel 7.0.14 vs
  9.1.1/6.17 on grayson/pve — align during the Phase-3 patch window.

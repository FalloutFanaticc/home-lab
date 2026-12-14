# Proxmox Host Hardening — Proposed Implementation Plan

**Status: Phase 1 (SSH) IMPLEMENTED + VERIFIED on grayson, pve, and
steamdeck (2026-12-13). Phase 2 (firewall) IMPLEMENTED + VERIFIED on all
three hosts (2026-12-13; `cluster.fw` master switch + per-node
`host.fw` — see `hosts/firewall/README.md` for the PVE 9.3 file model
and the management-ipset deviation). Phases 3–6 proposed.** Companion to
`proxmox-host-security-audit.md` (evidence + findings H1–H3, M1–M7, L*).
Every phase is independently verifiable and revertible; apply in order,
one host at a time (grayson first — it holds control plane + PBS +
HAOS; pve second), with `scripts/verify-cluster.sh` + Jellyfin checks
after each phase. Estimated total: one maintenance window per host
(~1–2h each incl. patch reboot).

## Phase 0 — Inventory & safety snapshots (no changes)
- Snapshot host configs to Git (new `hosts/inventory/<host>/`):
  `sshd -T` output, `/etc/ssh/sshd_config.d/`, `pveum user list`,
  `pveum acl list`, token names, `authorized_keys` **comments only**
  (fingerprints via `ssh-keygen -lf`, never key material),
  `/etc/pve/firewall/*`, `datacenter.cfg`, `jobs.cfg`, `pvesm status`.
- Record rollback artifacts: tarball of `/etc/ssh`, `/etc/pve/firewall`,
  `/etc/fail2ban` (if any) per host, stored off-host (workstation).
- Confirm a *second* working admin path before touching SSH
  (console/IPMI or second key session held open during Phase 1).

## Phase 1 — SSH hardening (H1, M2) [Ansible: `sshd-hardening`]
- Drop-in `/etc/ssh/sshd_config.d/10-hardening.conf`:
  `PermitRootLogin prohibit-password`, `PasswordAuthentication no`,
  `KbdInteractiveAuthentication no`, `MaxAuthTries 3`,
  `AllowUsers root homelab-ro` (hosts have no other human users).
- Key inventory cleanup in the same change: remove grayson
  `drill-extract`, de-duplicate root keys, keep operator + cluster-peer
  + automation keys (document owners in inventory).
- Verify *before* reload: `sshd -t`, new-session key login test,
  automation paths (root@ key from workstation, drill scripts use
  root key ✓ unaffected by prohibit-password).
- Rollback: delete drop-in + `systemctl reload ssh`.

## Phase 2 — Host firewall (H2, M3, M4) [PVE firewall, Git-snapshotted]
Enable PVE cluster firewall (`datacenter.cfg: firewall 1`) with host
rulesets per node (default DROP inbound, log drops):
- SSH 22: from workstation (192.168.0.38), cluster peers (.28/.35),
  control/worker nodes (.66/.67) as needed.
- PVE API 8006: same mgmt sources as SSH.
- SPICE 3128: mgmt sources only (or disable spiceproxy if unused —
  decide in review; VNC via pveproxy remains).
- rpcbind 111 + NFS 2049 + mountd/statd ephemeral range: only .66/.67
  (pve); grayson: no NFS server — block 111/2049 inbound entirely.
- Corosync (5405–5412/udp multicast) + pmxcfs + migration: cluster-internal only.
- Outbound: default ACCEPT (updates, PBS, registries), except block
  outbound rpcbind responses to non-peers if trivially expressible.
Verify: PVE UI from workstation, SSH from both peers, `verify-cluster.sh`,
NFS mount test, backup job dry-check (`vzdump --dry-run` equivalents),
PBS prune job still scheduled. Rollback: `firewall: 0` in datacenter.cfg
+ reload (instant).

## Phase 3 — Patching discipline (M1) [Ansible: `pkg-upgrades`]
- Apply pending security updates in a window: snapshot VMs first
  (pvesm/proxmox-backup already in place), `apt-get dist-upgrade`,
  reboot host, verify autostart (121/123 onboot=1 ✓, CTs onboot ✓),
  align grayson proxmox-ve to 9.2.0.
- Enable `unattended-upgrades` for **security pocket only**,
  `Automatic-Reboot=false` (manual reboot windows; hosts carry prod VMs),
  staggered (grayson then pve, days apart). Enable fail2ban sshd jail
  (bantime 1h, log-aware) sized for LAN (mostly hygiene vs compromised
  LAN devices).

## Phase 4 — Privileged containers & sudo (H3)
- Remove `pct exec *` from `homelab-ro` sudoers (keep list/config/status).
- CT 105 (nextcloud) + CT 112 (romm): rebuild as unprivileged
  (userns ID-mapped Docker-in-LXC already proven pattern on CT 110);
  CT 101/102: retire when group-6 rollback copies are decommissioned
  (tracked in `kubernetes/apps/media/group6/README.md` decision).
- Until rebuilt: document accepted risk; these CTs are LAN-only services.

## Phase 5 — Identity hygiene (M2/M5/M7)
- Enroll TOTP for root@pam (+ any human PVE users); set API token
  expiries (~365d) with rotation entries in the runbook.
- PBS: confirm the vzdump auth path before touching api@pbs roles
  (DatastoreAudit today; backups work via PVE storage credentials —
  document which identity actually writes, then set expiry accordingly).

## Phase 6 — Logging visibility
- Confirm journald persistence + retention on both hosts; forward host
  auth/fail2ban logs into Loki via a host journal exporter or Alloy
  host scrape (filelog on `/var/log/auth.log` via existing Alloy only
  covers pods today — hosts need a small shipper or systemd-journal
  source). Alert on SSH failure bursts (Prometheus `node_systemd_unit_state`
  or Loki query → Alertmanager rule).

## Phase 2 review (2026-12-13, implemented same day)

Draft ruleset: `hosts/firewall/host.fw` (single shared file — `/etc/pve/firewall`
is pmxcfs-replicated, so per-host drafts were merged). Inventory and
activation order: `hosts/firewall/README.md`. Rule-by-rule verdicts:

| Draft rule | Purpose | Verdict |
|---|---|---|
| Loopback ACCEPT | host-local services (85/25/323) | Keep |
| SSH 22 from .38/.28/.35 | management + peer automation | Keep (key-only since Phase 1) |
| API 8006 from .38/.28/.35/.66/.67 | UI + in-cluster pve-exporter | Keep |
| SPICE 3128 from .38/.28/.35 | console access mgmt-only | Keep; consider disabling service entirely if SPICE unused |
| API 6443 from podCIDR/.66/.67/peers/.38 | pods (node-IP endpoint), kubelets, workstation kubectl | **Added in review** — was missing; without it pods lose API |
| Kubelet 10250 from .66/.28/.35 | apiserver→kubelets (exec/logs/metrics) | **Added in review** |
| Flannel VXLAN 8472/udp peer↔peer | pod overlay node↔node | **Added in review** |
| Embedded etcd 2379:2380 from .66/.67/.68 | 3-server HA peer/client (added 2026-12-13 with server3) | Keep — member IPs only |
| Corosync 5405:5412 udp+tcp peer | cluster quorum (knet) | Keep (was UDP-only; TCP added for knet fallback) |
| Migration ephemeral TCP 32768:60999 peer | live-migration data channel | Keep — broad range but peer-scoped; unavoidable (negotiated ports) |
| Scrapes 9100/8080 from podCIDR | Prometheus→node-exporter/cAdvisor hostNetwork DaemonSets | **Added in review** — was missing; would have blinded monitoring |
| NFS 111/2049 + pinned 32766:32767 from .66/.67 | NFS server (pve) | Keep **only after pinning** (see below); grayson has no listener |

Missing/overly-broad analysis:
- No rule allows inbound 2049/111 on grayson (no NFS server there) ✓ intended.
- Peer ephemeral migration range is the only broad ingress; source-locked to the peer node.
- Prometheus/cAdvisor scrapes originate from pod IPs — podCIDR-scoped ✓.
- PBS traffic (host→CT100 .25:8007, guest-bridged) and guest↔guest LAN flows do not traverse host INPUT and are unaffected by the host ruleset.
- Outbound stays ACCEPT (updates/PBS/registries); no egress rules drafted.

**Required changes before activation:**
1. ~~Pin mountd/statd ports on pve~~ **DONE 2026-12-13** via systemd
   drop-ins (Debian units ignore `/etc/default/*OPTS`):
   `hosts/pve/nfs-pinned-port.conf` (32767) + `nfs-statd-pinned-port.conf`
   (32766); verified with rpcinfo/ss/fresh mount.
2. ~~Set `firewall=0` on guest NICs with `firewall=1`~~ **DONE
   2026-12-13** for VMs 121/123/998 net0, 106 net0+net1, and explicitly
   124 net0 (118 + all CTs already had no flag).
3. Confirm `pve-firewall` service behavior on first enable with a held
   SSH session + 240s auto-rollback timer (per README activation order).

**Rollback:** remove the node's `host.fw` (per-node) or set
`enable: 0` in `/etc/pve/firewall/cluster.fw` (global), then
`systemctl restart pve-firewall` (seconds; no guest restarts).
Note: PVE 9.3 has no datacenter.cfg `firewall:` key (schema rejects
it) — cluster.fw `[OPTIONS] enable` is the master switch, discovered
during activation when the first attempt silently applied nothing.

## Verification matrix (every phase)
`scripts/verify-cluster.sh` PASS · Jellyfin int+ext Healthy · Flux True ·
PBS backup completed post-change · `sshd -T` expected values · new SSH
session with key (and password auth rejected) · PVE UI login from
workstation · cluster quorum 3/3 · host MemAvailable sane.

## Explicitly out of scope
No VLANs, no Proxmox networking/bridge changes, no guest restarts except
the Phase-3 host reboot window, no SOPS/age changes, no CNI replacement.
Balloon settings stay as-is (8080 = no-shrink; see DR runbook).

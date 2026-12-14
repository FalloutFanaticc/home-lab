# Proxmox Host Security Audit (2026-12-13, read-only)

Hosts audited: `pve` (192.168.0.35) and `proxmoxgrayson` (192.168.0.28),
plus `steamdeck` (192.168.0.74), which joined the cluster on 2026-12-13
after the initial audit (now a 3-node cluster, quorum 3/3). No other
Proxmox hosts exist in the infrastructure configuration. Method: read-only SSH
inspection (sshd effective config, listeners, PVE users/ACLs/tokens,
firewall state, guest configs, storage, package state, journals).
**No configuration was modified during this audit.** Secrets (key
material, password hashes, token secrets) were never read or printed;
only counts, names, and public metadata were collected.

Versions: pve-manager 9.1.1 on both; proxmox-ve 9.2.0 (pve) vs 9.1.0
(grayson); kernel 6.17.2-1-pve both.

**Implementation status (2026-12-13):** Phase 1 (SSH hardening, finding
H1) is **implemented and verified on both hosts** — `sshd_config.d/10-hardening.conf`
(`PermitRootLogin prohibit-password`, `PasswordAuthentication no`,
MaxAuthTries 3), validated with `sshd -t`, applied via reload with a held
master session, fresh key logins pass, password attempts rejected
(`Permission denied (publickey)`), PVE API/PBS/quorum/guests healthy on
both hosts; backups at `/root/ssh-backup-20261213-*` on each host.
Canonical copy: `hosts/ssh/10-hardening.conf`. Phase 2 (firewall) is
**prepared but not enabled**: listener inventory taken and draft host
rulesets written to `hosts/firewall/{grayson,pve}.fw` for review.

## Management-plane exposure map

Router forwards only WAN 80+443 → cluster Traefik (.66/.67). Everything
below is therefore **LAN-reachable** (192.168.0.0/24), not internet-facing,
unless noted. Both hosts have iptables INPUT policy **ACCEPT** (PVE
firewall disabled cluster-wide; no datacenter/host rulesets), so every
listener binds without source restriction beyond the LAN itself.

| Service | Port | pve bind | grayson bind | Auth |
|---|---|---|---|---|
| SSH | 22 | 0.0.0.0+:: | 0.0.0.0+:: | keys (9–10 root keys) **+ root password enabled** |
| PVE API/UI (pveproxy) | 8006 | * (all) | * (all) | PVE users/tokens (all Auditor except root@pam); no TOTP anywhere |
| SPICE proxy | 3128 | * (all) | * (all) | PVE ticket auth |
| rpcbind | 111 | 0.0.0.0+:: | 0.0.0.0+:: | unauthenticated (portmapper protocol) |
| NFS server (nfsd+mountd+statd) | 2049 + dynamic | 0.0.0.0+:: (pve only) | — | exports limited to .66/.67 (src-checked by mountd) |
| Postfix SMTP | 25 | 127.0.0.1 only | 127.0.0.1 only | local submission only ✓ |
| pvedaemon | 85 | 127.0.0.1 only | 127.0.0.1 only | local ✓ |
| Corosync / pmxcfs | 5405–5412 multicast+UDP, cluster RNA | cluster | cluster | knet encrypted ✓ |
| PBS (CT 100 on grayson) | 8007 at 192.168.0.25 | — | CT-local | PBS users/tokens (below) |

## Host-by-host summary

### pve (192.168.0.35)
- SSH: `PermitRootLogin yes`, `PasswordAuthentication yes`, root password
  set (usable), MaxAuthTries 6, modern cipher/KEX lists, no fail2ban.
  Auth failures (7d): **1**. Last logins: root from LAN.
- PVE users (cluster-shared): root@pam (Administrator implied), ai@pve,
  api@pam, hermes@pve, homelab-ai@pve, prometheus@pve — all non-root
  accounts hold **PVEAuditor only** (verified in ACL list). 5 API tokens
  (`ai`, `agent`, `ro`, `homepage`, `exporter`), all Auditor, none expiring.
  TOTP enrolled: **none** (0 `totp:` entries).
- Root authorized_keys: 9 keys (root@pve ×2, root@proxmoxgrayson ×2,
  falloutfanaticc@cachyos, root@docker, homelab-ops,
  homelab-proxmox-2026-11-30, +1 blank/dup) — no drill leftover here.
- Guests: VM 123 (agent ✓, balloon 8080 = no-shrink, onboot 1); CT 101
  Docker host **privileged** (implicit), CT 102 **privileged**,
  CT 105 nextcloud **privileged**, CT 112 romm **privileged (explicit
  unprivileged: 0)**, CT 114/120 unprivileged; nesting=1 on most CTs.
  No custom QEMU `args:` anywhere. No snapshots lingering.
- Storage: local-lvm thin 49.8% used; `media` dir 86.6% (2.88 TiB total,
  241G avail); pbss (PBS) 30.6%.
- Updates: **212 upgradable (73 security)**; unattended-upgrades absent.

### grayson (192.168.0.28)
- SSH/firewall posture mirrors pve (root+password yes, INPUT ACCEPT,
  no fail2ban). Auth failures (7d): **0**. Root logins seen only from
  192.168.0.35 (cluster peer) in `last` output.
- Root authorized_keys: 10 lines incl. a stale **`drill-extract` key**
  (temporary key from the 2026-12-13 extraction drill, removed from pve
  but never from grayson) plus duplicate/legacy entries.
  `sudoers.d/homelab-ro` grants NOPASSWD `pct list/config/exec *` +
  `qm list` etc. — `pct exec *` into privileged CTs is effectively
  host-root (see Finding H3 interaction).
- Guests: VM 121 (agent ✓, balloon 8080, onboot 1 — set 2026-12-13;
  previously unset, which is why it did not autostart after the host
  reboot), VM 118 HAOS (agent enabled, onboot 1), VM 106 OpnSense
  (stopped, no qemu-agent line, single NIC — not an inline firewall as
  configured today), CTs 100 (PBS), 103, 104, 107, 108, 109, 110, 111,
  113 — **all unprivileged** ✓.
- PBS (CT 100): users root@pam, api@pbs, homepage@pam. ACLs:
  api token = DatastoreAudit on `/`, homepage token = Audit on `/`.
  Prune+GC weekly Sat 18:15. Datastore `main` on /mnt/datastore.
- Updates: **296 upgradable (92 security)** — the larger backlog;
  proxmox-ve meta-package one minor behind pve (9.1.0 vs 9.2.0;
  pve-manager identical 9.1.1).

### steamdeck (192.168.0.74, added 2026-12-13)
- Steam Deck hardware running Proxmox VE 9.3.1 (pve-manager 9.3.1, kernel
  7.0.14-30-pve — newer than the 9.1.1/6.17 cluster; mixed-version cluster,
  tolerated by PVE for management, align during patch phase). Uptime 24m
  at audit; on AC power (battery 74%).
- Posture mirrors a stock install: SSH root+password enabled (same H1),
  rpcbind/API/SPICE listeners, no fail2ban/unattended-upgrades, INPUT
  ACCEPT, only 28 upgradable packages (fresh install).
- Root authorized_keys (11 lines) includes the same key set as the other
  hosts (copied inventory) — including the stale `drill-extract` key also
  lingering on grayson (M2 applies).
- Storage: local-lvm 148G on internal NVMe (0% used, no guests yet),
  pbss shared ✓. No guests configured yet.
- For Phase 2: peer rules in the shared `host.fw` draft now include
  .74 (corosync/migration/SSH/API); its battery-backed, mobile-hardware
  nature makes sleep/hibernate masking worth verifying at activation.

## Prioritized findings

### High
- **H1 — Root SSH password auth + no rate limiting (both hosts).**
  `PermitRootLogin yes` + `PasswordAuthentication yes` + usable root
  password + no fail2ban + INPUT ACCEPT. LAN-only reachability is the
  only mitigation. *Remediation:* `PermitRootLogin prohibit-password`,
  `PasswordAuthentication no` (automation uses root keys — verified
  compatible), MaxAuthTries 3, then fail2ban sshd jail. Declarative via
  Ansible sshd drop-in (see plan).
- **H2 — No host firewall filtering (both hosts).** PVE cluster firewall
  disabled; iptables INPUT ACCEPT; 22/8006/3128/111/2049(+dynamic
  mountd/statd ports) reachable from any LAN device. *Remediation:*
  enable PVE firewall with scoped rules (mgmt from workstation/cluster
  peers, NFS 2049+111+mountd only from .66/.67, corosync/migration
  cluster-internal), default-drop inbound with logging — or equivalent
  nftables via Ansible. Declarative: PVE firewall configs live in
  pmxcfs (`/etc/pve/firewall/`, `datacenter.cfg`) — snapshot to Git.
- **H3 — Privileged containers on pve** (CT 101, 102, 105 implicit;
  CT 112 explicit). Container root == host root on those guests; combined
  with `homelab-ro` sudo `pct exec *`, that sudo rule is a host-root
  equivalent on pve. *Remediation:* rebuild CT 105/112 unprivileged
  (userns-remapped Docker/ROMM stacks), retire CT 101/102 when the
  group-6 rollback copies are finally decommissioned; meanwhile remove
  `pct exec` from homelab-ro sudoers or scope it to read-only verbs.

### Medium
- **M1 — Patch backlog + no unattended upgrades** (212–296 packages,
  73–92 security, both hosts; fail2ban absent). *Remediation:* staged
  patch window (evacuate/restart guests in order), enable
  unattended-upgrades security-only with documented reboot policy, align
  grayson proxmox-ve to 9.2.0. Kernel is current (6.17.2-1-pve both).
- **M2 — Stale/duplicate root SSH keys** (9–10 per host incl. duplicates,
  legacy `root@docker`, grayson-only `drill-extract`). *Remediation:*
  inventory owners in Git, remove drill-extract + duplicates, keep:
  operator workstation(s), cluster peer keys, automation key(s).
- **M3 — rpcbind + NFS dynamic ports exposed LAN-wide on pve**
  (mountd/statd on ephemeral ports, all interfaces). Exports themselves
  are source-restricted (.66/.67) ✓, but portmapper/mountd probing is
  open to the LAN. *Remediation:* covered by H2 firewall scoping
  (111/2049/mountd range only from .66/.67); optionally pin mountd/statd
  ports. Grayson runs rpcbind with no NFS server role — can be masked
  after H2 rules are in place.
- **M4 — SPICE proxy (3128) binds all interfaces on both hosts** though
  consoles are used via VNC/pveproxy tickets in practice. *Remediation:*
  firewall-scope to mgmt sources (H2) or disable service if SPICE unused.
- **M5 — No TOTP/WebAuthn on any PVE account** (incl. root@pam); API
  tokens never expire (5 tokens, all Auditor ✓ least-privilege is good).
  *Remediation:* enroll TOTP for human admin(s); set token expiry ~1y
  with rotation runbook entry.
- **M6 — Guest agent coverage:** running VMs 121/123/118 have agents ✓;
  VM 106 OpnSense stopped + no agent (dormant; revisit only if revived).
  VM 998 (stopped test VM) is configured with agent ✓.
- **M7 — PBS token posture:** api@pbs!api = DatastoreAudit (read) yet
  nightly vzdump writes succeed via the PVE-side storage auth — verify
  the exact auth path before touching roles (risk of breaking backups);
  homepage token Audit ✓. No expiry on PBS tokens either.

### Low / informational (verified good)
- All non-root PVE accounts/tokens are PVEAuditor (least privilege) ✓;
  PBS tokens are read-role ✓. No custom QEMU `args:` on any VM ✓.
  No lingering snapshots on 121/123/118 ✓. Modern SSH cipher/KEX lists ✓.
  Postfix + pvedaemon localhost-only ✓. Auth failures ~0–1/week (LAN-only
  exposure is working as a control today) ✓. CTs on grayson all
  unprivileged ✓. VM 121/123 onboot=1 (fixed 2026-12-13) ✓.
- proxmox-ve 9.1.0 vs 9.2.0 meta drift (component versions identical) — align during M1.

## Declarative management assessment

Hosts are Debian/PVE (not NixOS) — declarative management vehicle for the
remediation is **Ansible** (new `hosts/ansible/` inventory+playbooks in
this repo) for OS-level items (sshd drop-ins, fail2ban, unattended-upgrades,
authorized_keys inventory, service states) and **Git-snapshotted pmxcfs
configs** for PVE-native items (firewall rulesets, users/ACLs, job
configs, VM/CT configs). Guest-level hardening stays NixOS/GitOps as today.
Proposed sequencing, verification, and rollback are in
`proxmox-host-hardening-plan.md`.

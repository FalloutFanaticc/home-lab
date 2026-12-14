# Proxmox host firewall — Phase 2 preparation (NOT ENABLED)

Status: **draft for review.** Nothing in this directory is applied.
Cluster firewall is currently disabled (`datacenter.cfg` has no
`firewall:` key, `pve-firewall` service active but inert), guest
firewalls are mostly off, and host INPUT policy is ACCEPT.

Cluster nodes (2026-12-13): grayson 192.168.0.28, pve 192.168.0.35,
steamdeck 192.168.0.74 (joined after the initial audit; peer rules in
`host.fw` include it). The shared `host.fw` replicates to all three
nodes via pmxcfs. Steamdeck additionally runs on battery-backed mobile
hardware — verify sleep/hibernate targets are masked before relying on
it for guests.

## Listener inventory (verified 2026-12-13)

| Service | grayson (.28) | pve (.35) | Notes |
|---|---|---|---|
| SSH 22 | 0.0.0.0+:: | 0.0.0.0+:: | key-only since Phase 1 |
| PVE API 8006 | * | * | pveproxy |
| SPICE proxy 3128 | * | * | ticket-auth |
| rpcbind 111 | 0.0.0.0+:: | 0.0.0.0+:: | grayson has no NFS server role |
| NFS 2049 + mountd/statd | — | 0.0.0.0+:: **ephemeral ports** | exports restricted to .66/.67 at mountd layer |
| Corosync | UDP 5405 (bound iface IP) | UDP 5405 | knet 5405–5412 peer-only in draft |
| Postfix 25, pvedaemon 85, chronyd 323 | 127.0.0.1 | 127.0.0.1 | loopback only ✓ |

No existing iptables/nftables custom rules on either host (3-line
default policies) — PVE firewall will be the only filtering layer, no
conflicts expected. PBS (CT 100 @192.168.0.25:8007) and all guest↔guest
bridged traffic do **not** traverse host INPUT; HOST-firewall-only
enablement leaves guest forwarding untouched **provided guest NIC
firewall flags stay 0** (see activation step 2).

## Required pre-activation changes (none applied yet)

1. **Pin NFS ports on pve:** set `RPCMOUNTDOPTS="--port 32767"` and
   `STATDOPTS="--port 32766"` in `/etc/default/nfs-kernel-server`,
   restart `nfs-server` (brief mountd restart; established kernel NFS
   mounts survive, new mounts retry). Verify with `ss` + a fresh mount.
   Until pinned, the draft’s 32766:32767 rules do not cover mountd/statd.
2. **Guest firewall flags:** VMs 121, 123, 106, 998 currently have
   `firewall=1` on net0 (106 also net1). If the cluster firewall is
   enabled, PVE guest default policies would suddenly apply to them
   (default DROP inbound) and break K3s/NFS/API flows. Before enabling:
   `qm set <vm> -net0 <same>,firewall=0` for every guest (live-applied,
   no restart), CTs already have no flag. Guest protection then rests on
   guest OS firewalls (NixOS guests ✓) + the new host rules — documented
   trade-off for review.

## Activation order (proposed, one host at a time)

1. Pin NFS ports on pve; verify mounts + `showmount`.
2. Set `firewall=0` on guest NICs listed above (121, 123, 106, 998).
3. Install shared `host.fw` → `/etc/pve/firewall/host.fw` on grayson
   (pmxcfs replicates it cluster-wide; confirm the copy on pve).
4. Enable: add `firewall: 1` to `/etc/pve/datacenter.cfg`, run
   `systemctl restart pve-firewall` on grayson. **Hold an SSH session
   open during this step.**
5. Verify from workstation + peer: new SSH session, PVE UI login,
   `pvecm status` quorum, PBS listing, NFS fresh mount, cluster health
   (`scripts/verify-cluster.sh`, Jellyfin int+ext).
6. Repeat verify from pve side; if anything fails, rollback (below)
   before proceeding. Only then consider the change “done” on grayson;
   pve uses the same replicated files (no second install needed beyond
   service restart there).

## Rollback procedure

```bash
# On either host (pmxcfs propagates datacenter.cfg):
sed -i '/^firewall:/d' /etc/pve/datacenter.cfg
systemctl restart pve-firewall
# Optional: rm /etc/pve/firewall/host.fw to return to stock state.
```

Host INPUT returns to ACCEPT within seconds; no guest restarts involved.

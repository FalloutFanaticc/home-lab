# Proxmox host firewall — Phase 2 preparation (NOT ENABLED)

Status: **activation in progress (2026-12-13)** — prerequisites below are
done; hosts are enabled one at a time (grayson → pve → steamdeck) by
adding `firewall: 1` to `datacenter.cfg` (pmxcfs-replicated) and
restarting `pve-firewall` on that node only, each with a rollback timer
(see Activation). Until a node's service is restarted it is unaffected
even though the config file is cluster-wide.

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

## Required pre-activation changes

1. **Pin NFS ports on pve — DONE 2026-12-13.** Debian's
   `nfs-mountd`/`rpc-statd` units ignore `/etc/default/*OPTS`, so ports
   are pinned via systemd drop-ins (`hosts/pve/nfs-pinned-port.conf` +
   `nfs-statd-pinned-port.conf` → mountd 32767, statd 32766, tcp+udp).
   Verified: `rpcinfo -p`, `ss`, fresh mount from server3 (.68).
2. **Guest firewall flags — DONE 2026-12-13.** `firewall=0` set live on
   VM 121 net0, VM 123 net0, VM 998 net0, VM 106 net0+net1; VM 124 set
   explicitly too; VM 118 and all CTs already had no flag. Guest
   protection rests on guest OS firewalls (NixOS guests ✓) + host rules.

## Activation order (one host at a time: grayson → pve → steamdeck)

Prereqs: prerequisites above verified; `host.fw` from this directory
installed at `/etc/pve/firewall/host.fw` (pmxcfs replicates; confirm on
all three nodes). Per node:

1. Arm the rollback timer on the target node (auto-rollback unless the
   OK marker appears within 240s):

   ```bash
   rm -f /root/fw-ok
   nohup bash -c 'sleep 240; [ -f /root/fw-ok ] || { sed -i "/^firewall:/d" /etc/pve/datacenter.cfg; systemctl restart pve-firewall; }' >/var/log/fw-rollback.log 2>&1 &
   ```

2. Add `firewall: 1` to `/etc/pve/datacenter.cfg` (once, cluster-wide
   file; other nodes unaffected until their own service restart), then
   `systemctl restart pve-firewall` on the target node. Keep the
   enabling SSH session open.
3. Verify from the workstation with **new** connections: SSH to target,
   `https://<target>:8006` reachable, peer SSH, `pvecm status` quorum,
   `pvesm list pbss`, NFS fresh mount (pve step), VM/CT reachability,
   and `scripts/verify-cluster.sh` + Jellyfin int/ext.
4. On pass: `touch /root/fw-ok` on the target (disarms the timer;
   remove the marker before the next host).

## Rollback procedure

```bash
# On either host (pmxcfs propagates datacenter.cfg):
sed -i '/^firewall:/d' /etc/pve/datacenter.cfg
systemctl restart pve-firewall
# Optional: rm /etc/pve/firewall/host.fw to return to stock state.
```

Host INPUT returns to ACCEPT within seconds; no guest restarts involved.

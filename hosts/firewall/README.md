# Proxmox host firewall — Phase 2 (IMPLEMENTED 2026-12-13)

Status: **active on all three hosts** (verified: new SSH/API sessions,
quorum 3/3, PBS, NFS fresh mounts, `scripts/verify-cluster.sh` PASS,
Jellyfin int/ext Healthy).

File model on PVE 9.3 (learned the hard way — the original draft put
everything in `/etc/pve/firewall/host.fw` + `datacenter.cfg firewall: 1`,
both wrong for 9.3):

- **`/etc/pve/firewall/cluster.fw`** (this repo: `cluster.fw`) —
  pmxcfs-replicated master switch + default policies
  (`enable: 1`, `policy_in: DROP`, `policy_out: ACCEPT`). Datacenter.cfg
  has no `firewall` key in 9.3 (schema rejects it).
- **`/etc/pve/nodes/<nodename>/host.fw`** (this repo: `host.fw`) —
  node-local host rules ([OPTIONS] accepts `enable: 1` only; policies
  live in cluster.fw). Installed per node; changing the file makes
  `pve-firewall` reload that node automatically (observed
  2026-12-13: installing cluster.fw alone immediately DROPped input on
  pve/steamdeck, which broke NFS mounts until their host.fw landed).

Known deviation: PVE auto-adds the LAN /24 to the built-in `management`
ipset and RETURNs 22/8006/3128/VNC/60000-60050 from ipset sources after
our rules — i.e. those authenticated mgmt ports remain LAN-reachable
(key/ticket auth still required; SSH is key-only since Phase 1). All
other ports follow `host.fw` strictly (verified DROP). Overriding the
management ipset is not supported cleanly (code unconditionally pushes
the detected localnet), so this is accepted and documented.

Cluster nodes: grayson 192.168.0.28, pve 192.168.0.35,
steamdeck 192.168.0.74. Steamdeck sleep/hibernate targets are masked
(`hosts/steamdeck/`), verified before it took VM 124.

## Listener inventory (verified 2026-12-13)

| Service | grayson (.28) | pve (.35) | Notes |
|---|---|---|---|
| SSH 22 | 0.0.0.0+:: | 0.0.0.0+:: | key-only since Phase 1 |
| PVE API 8006 | * | * | pveproxy |
| SPICE proxy 3128 | * | * | ticket-auth |
| rpcbind 111 | 0.0.0.0+:: | 0.0.0.0+:: | grayson has no NFS server role |
| NFS 2049 + mountd/statd | — | 2049 + **pinned** 32766/32767 | exports restricted to .66/.67/.68 at mountd layer |
| Corosync | UDP 5405 (bound iface IP) | UDP 5405 | knet 5405–5412 peer-only in host.fw |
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

## Activation procedure (used 2026-12-13, grayson → pve → steamdeck)

Per node, with exactly **one** rollback timer (multiple concurrent
timers + premature marker deletion caused a spurious auto-rollback
during the first grayson attempt — arm one, touch the marker, and only
delete it after confirming the timer PID has exited):

1. Install `cluster.fw` (replicated; do this first — it enables DROP
   policy cluster-wide immediately, so install each node's `host.fw`
   promptly after) and arm the timer on the target node:

   ```bash
   rm -f /root/fw-ok
   nohup bash -c 'sleep 240; [ -f /root/fw-ok ] || { rm -f /etc/pve/nodes/$(hostname)/host.fw; systemctl restart pve-firewall; }' >/var/log/fw-rollback.log 2>&1 &
   ```

2. Install `host.fw` → `/etc/pve/nodes/<nodename>/host.fw` on the target
   (daemon auto-applies on pmxcfs change; `systemctl restart
   pve-firewall` also fine). Keep the enabling SSH session open.
3. Verify from the workstation with **new** connections: SSH,
   `https://<target>:8006`, peer SSH, `pvecm status` quorum,
   `pvesm list pbss`, NFS fresh mount, negative probe (non-listed
   source/port DROP), `scripts/verify-cluster.sh`, Jellyfin int/ext.
4. `touch /root/fw-ok`; confirm timer PID exited after expiry before
   deleting the marker or moving to the next host.

## Rollback procedure

```bash
# Per-node off (target node):
rm /etc/pve/nodes/<nodename>/host.fw
systemctl restart pve-firewall   # only if auto-reload does not fire

# Global off (any node; cluster.fw is replicated):
sed -i 's/^enable: 1/enable: 0/' /etc/pve/firewall/cluster.fw
systemctl restart pve-firewall   # repeat on each node
# or: mv /etc/pve/firewall/cluster.fw /root/cluster.fw.off
```

Host INPUT returns to ACCEPT within seconds; no guest restarts involved.

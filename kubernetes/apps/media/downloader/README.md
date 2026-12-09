# Downloader migration

## Target topology

Deploy qBittorrent and slskd as containers in one Kubernetes Pod with Gluetun.
Containers in a Pod share one network namespace, matching the current Docker
`network_mode: service:gluetun` arrangement.

- Gluetun owns the Pod network namespace and WireGuard tunnel.
- qBittorrent and slskd share that namespace; they do not get independent
  network interfaces or routes.
- The shared media PVC is mounted at `/data` in all three containers.
- qBittorrent downloads to `/data/downloads/qbittorrent`.
- slskd downloads to `/data/downloads/slskd`, and sees music/books at
  `/data/music` and `/data/books`.
- qBittorrent and slskd each receive a separate persistent configuration PVC.
- Services expose only the required LAN-facing web UIs and Soulseek listener
  ports. The Gluetun control API must remain cluster-internal or otherwise
  access-controlled.

## Security invariants

1. Keep Gluetun's firewall enabled. Do not use host networking.
2. Do not expose qBittorrent or slskd through a separate Pod or Service that
   bypasses the Gluetun network namespace.
3. Do not deploy until WireGuard credentials are stored in a Kubernetes Secret
   created out-of-band. Secret values must never be committed to Git.
4. Validate VPN egress from both downloader containers and prove that traffic
   is blocked when the tunnel is unavailable before cutover.
5. Do not enable broad Pod privilege. Grant only `NET_ADMIN` to Gluetun and
   map the host's `/dev/net/tun` device after verifying it exists on the
   selected K3s node.
6. Preserve the existing Docker stack until the Kubernetes replacement passes
   all validation checks.

## Required pre-deployment decisions

- Pin Gluetun and downloader images by explicit version or digest.
- Confirm the actual Gluetun port-forwarding configuration and the current
  qBittorrent port-sync behavior. The existing Docker mod cannot be assumed to
  work unchanged in Kubernetes.
- Confirm the exact LAN CIDR allowed through Gluetun's firewall. The recorded
  Gluetun configuration currently allows `192.168.1.0/24`, while the K3s
  nodes and Proxmox host are on `192.168.0.0/24`. Do not silently rewrite it.
- Verify `/dev/net/tun` exists on the K3s node and that the cluster's Pod
  Security Admission policy permits the narrowly scoped device mount and
  capability.
- Confirm the intended LAN addresses and ports for qBittorrent, slskd, and
  Gluetun's control endpoint.

## Cutover sequence

1. Create the WireGuard Secret locally on the cluster; never put it in Git.
2. Provision separate configuration PVCs and deploy the downloader Pod with
   no media-data migration or legacy shutdown.
3. Validate Gluetun health, VPN egress, kill-switch behavior, port forwarding,
   and application access.
4. Stop the legacy downloader containers during a controlled maintenance
   window before allowing the Kubernetes downloader to write to the same
   download directories.
5. Verify completed and in-progress downloads, paths, permissions, and
   application state.
6. Keep the legacy containers available for rollback until the Kubernetes
   workload is stable.

## Storage contract

The existing `media/media-data` claim is mounted at `/data`. Keep downloads
and final libraries on this same NFS filesystem so hardlink-based imports
remain possible. The media directories are not moved by this deployment.

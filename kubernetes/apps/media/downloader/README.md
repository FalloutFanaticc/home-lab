# Downloader migration

## Confirmed legacy topology

The current Docker deployment runs on the Debian 13 LXC at `192.168.0.18`.

- Gluetun image: `qmcgaw/gluetun` (currently unpinned; inspect the running
  digest before selecting a Kubernetes tag).
- qBittorrent image: `lscr.io/linuxserver/qbittorrent`.
- slskd image: `slskd/slskd`.
- qBittorrent and slskd use Gluetun's network namespace.
- Gluetun has `/dev/net/tun` mapped from the LXC host and the container has
  `NET_ADMIN`.
- Docker network: `download_default`, subnet `172.18.0.0/16`, gateway
  `172.18.0.1`.
- Published Gluetun ports: TCP 3000, 5030, 5031, 50300, 8080, and 8084.
  Ports 1080, 8000, 8388, and 8888 are not published.
- Gluetun control server listens on port 8000 inside the shared network
  namespace.
- Existing firewall outbound exception: `192.168.1.0/24`. The K3s nodes and
  Proxmox host use `192.168.0.0/24`; confirm intended policy before changing.
- Existing qBittorrent port synchronization uses
  `ghcr.io/t-anc/gsp-qbittorent-gluetun-sync-port-mod:main` with
  `GSP_GTN_PORT_INDEX=2`. The Compose configuration has no
  `VPN_PORT_FORWARDING_UP_COMMAND`; the mod polls Gluetun's control API and
  updates qBittorrent through its Web API.
- The existing Compose environment sets
  `HTTP_CONTROL_SERVER_AUTH_DEFAULT_ROLE={"auth":"none"}`. Replace this
  broad unauthenticated default with a least-privilege API role for the
  synchronizer in Kubernetes.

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
  ports. Do not publish Gluetun's control API as a Service.

## Port synchronization

The existing GSP mod polls Gluetun's `GET /v1/portforward` API and updates
qBittorrent's listening port through its Web API. It supports a standalone
container, so Kubernetes can run it as a fourth sidecar in the same Pod rather
than relying on Docker Mods. Preserve `GSP_GTN_PORT_INDEX=2`.

For the Kubernetes deployment:

- Configure Gluetun's control server with a dedicated API key and a role
  granting only `GET /v1/portforward`.
- Store the API key in a Kubernetes Secret, not in Git.
- Run the synchronizer sidecar with `GSP_GTN_API_KEY`,
  `GSP_GTN_PORT_INDEX=2`, and the localhost API addresses.
- Configure qBittorrent Web UI authentication so the synchronizer can update
  its port. Prefer a dedicated credential stored in a Secret; do not enable
  unauthenticated access beyond localhost.
- Pin the synchronizer image to an immutable digest or controlled release;
  do not rely indefinitely on the mutable `:main` tag.

## Security invariants

1. Keep Gluetun's firewall enabled. Do not use host networking.
2. Do not expose qBittorrent or slskd through a separate Pod or Service that
   bypasses the Gluetun network namespace.
3. Do not deploy until WireGuard credentials and the synchronizer API key are
   stored in Kubernetes Secrets created out-of-band. Secret values must never
   be committed to Git.
4. Validate VPN egress from both downloader containers and prove that traffic
   is blocked when the tunnel is unavailable before cutover.
5. Do not enable broad Pod privilege. Grant only `NET_ADMIN` to Gluetun and
   map the host's `/dev/net/tun` device after verifying it exists on the
   selected K3s node.
6. Preserve the existing Docker stack until the Kubernetes replacement passes
   all validation checks.
7. Keep Gluetun's control API internal to the Pod and restrict its role to the
   single read-only port-forwarding endpoint required by the synchronizer.

## Required pre-deployment decisions

- Pin Gluetun and downloader images by explicit version or digest.
- Verify the GSP standalone mode and qBittorrent API authentication against
  the existing configuration before replacing the Docker mod.
- Confirm the exact LAN CIDR allowed through Gluetun's firewall. Do not
  silently rewrite the currently configured `192.168.1.0/24`.
- Verify `/dev/net/tun` exists on the K3s node and that the cluster's Pod
  Security Admission policy permits the narrowly scoped device mount and
  capability.
- Confirm the intended LAN addresses and ports for qBittorrent, slskd, and
  any required web UIs.

## Cutover sequence

1. Create the WireGuard and synchronizer API Secrets locally on the cluster;
   never put them in Git.
2. Provision separate configuration PVCs and deploy the downloader Pod with
   no media-data migration or legacy shutdown.
3. Validate Gluetun health, VPN egress, kill-switch behavior, port forwarding,
   qBittorrent port synchronization, and application access.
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

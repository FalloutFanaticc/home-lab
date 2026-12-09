# Downloader migration

## Confirmed legacy topology

The current Docker deployment runs on the Debian 13 LXC at `192.168.0.18`.

- Gluetun image: `qmcgaw/gluetun`, currently running digest
  `sha256:e8be55ffa48c903610c0da6312922af8b660e0eb77bd0826886a2e7199e916ae`.
- qBittorrent image: `lscr.io/linuxserver/qbittorrent`, running digest
  `sha256:304b19cf94bf4fda534e0b086cab9c5f1a9e139a8180c05c0ad7d2ba1526fa99`.
- slskd image: `slskd/slskd`, running digest
  `sha256:ecd4026d4f8fb504e2cc55323efa2c1f5b56d20d3686b018249cc36b48ea17a6`.
- qBittorrent and slskd use Gluetun's network namespace.
- Gluetun has `/dev/net/tun` mapped from the LXC host and the container has
  `NET_ADMIN`.
- Docker network: `download_default`, subnet `172.18.0.0/16`, gateway
  `172.18.0.1`.
- Published Gluetun ports: TCP 3000, 5030, 5031, 50300, 8080, and 8084.
  Ports 1080, 8000, 8388, and 8888 are not published.
- Gluetun control server listens on port 8000 inside the shared network
  namespace.
- Confirmed LAN CIDR for Gluetun firewall access: `192.168.0.0/24`.
  The previous Compose value `192.168.1.0/24` was incorrect for this LAN.
- Existing qBittorrent port synchronization uses
  `ghcr.io/t-anc/gsp-qbittorent-gluetun-sync-port-mod:main` with
  `GSP_GTN_PORT_INDEX=2`. The Compose configuration has no
  `VPN_PORT_FORWARDING_UP_COMMAND`; the mod polls Gluetun's control API and
  updates qBittorrent through its Web API.
- The existing Compose environment sets
  `HTTP_CONTROL_SERVER_AUTH_DEFAULT_ROLE={"auth":"none"}`. Replace this
  broad unauthenticated default with a least-privilege API role for the
  synchronizer in Kubernetes.
- Both K3s nodes have `/dev/net/tun`.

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

The current forwarded port values are intentionally not migrated: Gluetun
will negotiate new forwarded ports when the Kubernetes tunnel starts.

For the Kubernetes deployment:

- Configure Gluetun's control server with a dedicated API key and a role
  granting only `GET /v1/portforward`.
- Store the API key in a Kubernetes Secret, not in Git.
- Run the synchronizer sidecar with `GSP_GTN_API_KEY`,
  `GSP_GTN_PORT_INDEX=2`, and the localhost API addresses.
- Configure qBittorrent Web UI authentication so the synchronizer can update
  its port. Store the synchronizer credential in a Secret.
- Pin the synchronizer image to an immutable digest or controlled release;
  do not rely indefinitely on the mutable `:main` tag.

## Security invariants

1. Keep Gluetun's firewall enabled. Do not use host networking.
2. Do not expose qBittorrent or slskd through a separate Pod or Service that
   bypasses the Gluetun network namespace.
3. Do not deploy until WireGuard credentials and synchronizer credentials are
   stored in Kubernetes Secrets created out-of-band. Secret values must never
   be committed to Git.
4. Validate VPN egress from both downloader containers and prove that traffic
   is blocked when the tunnel is unavailable before cutover.
5. Grant `NET_ADMIN` only to Gluetun and map the host's `/dev/net/tun`
   device. Avoid broad privilege escalation.
6. Preserve the existing Docker stack until the Kubernetes replacement passes
   all validation checks.
7. Keep Gluetun's control API internal to the Pod and restrict its role to
   the single read-only port-forwarding endpoint required by the synchronizer.
8. Keep the downloader namespace isolated; assess Pod Security Admission
   requirements before applying the workload because a host character-device
   mount and `NET_ADMIN` are not permitted by the standard restricted profile.

## Remaining pre-deployment checks

- Confirm Gluetun's supported API role syntax and minimum permissions for
  `GET /v1/portforward`.
- Select immutable Gluetun, qBittorrent, slskd, and standalone synchronizer
  image references. The running image digests are recorded above; confirm
  compatible tags before reusing them.
- Inspect qBittorrent's current config and the GSP script before deciding how
  to provision its Web API authentication in the standalone sidecar.
- Verify the cluster's Pod Security Admission policy and the selected node's
  device access behavior.
- Confirm exact LAN-facing ports and service exposure for qBittorrent,
  slskd, and the slskd listener.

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

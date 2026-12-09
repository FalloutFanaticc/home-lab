# Downloader migration

## Confirmed legacy topology

The current Docker deployment runs on the Debian 13 LXC at `192.168.0.18`.

- Gluetun image: `qmcgaw/gluetun`, running digest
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
- Existing qBittorrent port synchronization uses the GSP mod with
  `GSP_GTN_PORT_INDEX=2`. The mod polls Gluetun's control API and updates
  qBittorrent through its Web API. The existing forwarded port values are not
  migrated; Gluetun negotiates new values after the Kubernetes tunnel starts.
- The existing Compose environment sets
  `HTTP_CONTROL_SERVER_AUTH_DEFAULT_ROLE={"auth":"none"}`. Kubernetes must
  replace this with a least-privilege API role.

## Target topology

Deploy Gluetun, qBittorrent, slskd, and the GSP synchronizer in one Kubernetes
Pod. Pod containers share a network namespace, matching Docker's
`network_mode: service:gluetun` arrangement.

- Gluetun owns the Pod network namespace and WireGuard tunnel.
- qBittorrent and slskd share that namespace; they do not get independent
  network interfaces or routes.
- Place this workload in the dedicated `downloaders` namespace. Its
  Pod Security Admission `privileged` enforcement exception is isolated to
  the VPN downloader workload; do not label the general `media` namespace
  privileged.
- Mount the shared `downloaders/media-data` PVC at `/data`.
- qBittorrent downloads to `/data/downloads/qbittorrent`.
- slskd downloads to `/data/downloads/slskd`, and sees music/books at
  `/data/music` and `/data/books`.
- qBittorrent and slskd receive separate persistent configuration PVCs.
- Do not publish Gluetun's control API as a Service.

## Shared NFS volume mapping

The existing `media/media-data` PVC is dynamically provisioned by the NFS CSI
driver with `server: 192.168.0.35`, `share: /`, and `subDir: media`.
The backing directory observed on the NFS storage mount is
`/mnt/media/kubernetes/media`; the PVC UID in the CSI volume handle is not an
additional directory component.

Kubernetes PVCs are namespace-scoped, so the downloader namespace uses a
second, statically provisioned PV/PVC pair. That static PV points to the same
NFSv4 pseudo-root-relative path, `share: /media`. It has a distinct
`volumeHandle`, an explicit claim reference, and `Retain` reclaim policy.
This is a second mount of the same directory, not a copy or a new directory.
Do not delete either claim or PV as part of routine cleanup. Do not create a
second dynamic `nfs-media` claim; that would provision a different directory.

## Port synchronization and Gluetun API

The GSP project supports standalone operation using a LinuxServer base image
with its Docker Mod installed. In Kubernetes, that means a dedicated sidecar
using the same Pod network namespace, with `GSP_GTN_PORT_INDEX=2`,
`GSP_GTN_ADDR=http://127.0.0.1:8000`, and
`GSP_QBT_ADDR=http://127.0.0.1:8080`.

Gluetun's control server requires authentication. Provide a dedicated role in
its `config.toml`:

```toml
[[roles]]
name = "qbittorrent-port-sync"
routes = ["GET /v1/portforward"]
auth = "apikey"
apikey = "<generated-secret>"
```

Store the API key in a Kubernetes Secret and mount the matching Gluetun
`config.toml` from that Secret at `/gluetun/auth/config.toml`. Supply the
same key to the GSP sidecar through `GSP_GTN_API_KEY_FILE`. Do not publish
port 8000.

The current qBittorrent config has `WebUI\\LocalHostAuth=false`, which
allows localhost API access for the sidecar in the shared Pod network
namespace. Preserve that behavior only for localhost; do not expose the
unauthenticated API outside the Pod. The standalone GSP sidecar does not have
the qBittorrent config file mounted, so it runs in standalone mode.

## Security invariants

1. Keep Gluetun's firewall enabled. Do not use host networking.
2. qBittorrent, slskd, and GSP must remain in Gluetun's Pod network namespace.
3. Store WireGuard credentials and Gluetun API configuration in Kubernetes
   Secrets created out-of-band. Secret values must never be committed to Git.
4. Validate VPN egress from both downloader containers and prove that traffic
   is blocked when the tunnel is unavailable before cutover.
5. Grant `NET_ADMIN` only to Gluetun and map the host's `/dev/net/tun`
   device. Avoid broad privilege escalation.
6. Preserve the existing Docker stack until the Kubernetes replacement passes
   all validation checks.
7. Keep the Gluetun control API internal to the Pod and restrict its role to
   `GET /v1/portforward`.
8. Keep the Pod Security Admission exception scoped to the dedicated
   `downloaders` namespace.

## Storage and cutover sequence

1. Provision separate qBittorrent and slskd configuration PVCs using the
   `nfs-kubernetes` StorageClass. Keep their contents separate from the
   shared media PVC.
2. Copy the existing application configurations into those PVCs using a
   controlled migration pod. Do not start replacement apps against empty
   configuration directories.
3. Create the WireGuard and Gluetun API Secrets locally on the cluster.
4. Deploy the downloader Pod without stopping Docker or moving media data.
5. Validate Gluetun health, VPN egress, kill-switch behavior, port forwarding,
   qBittorrent port synchronization, and LAN UI access.
6. During a controlled cutover, stop legacy downloader containers before
   allowing Kubernetes to write to the same download directories.
7. Verify completed and in-progress downloads, paths, permissions, and
   application state. Keep Docker available for rollback until stable.

## Shared media storage contract

The existing `media/media-data` and `downloaders/media-data` claims mount the
same NFS directory at `/data`. Keep downloads and final libraries on this
same NFS filesystem so hardlink-based imports remain possible. Do not move,
rename, or delete existing media during the configuration-storage phase.

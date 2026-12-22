# Known gaps

Known, accepted limitations of the current RKE2 test cluster. These are not
fixed automatically; they are documented so they are not mistaken for
verified functionality.

## Authentik / CrowdSec middlewares

The CrowdSec and Authentik middlewares are installed as allow-all stubs
(CrowdSec: 401 on login; Authentik: no forward auth). The Authentik and
CrowdSec applications are not deployed, so admin pages behind
`/authentik` and CrowdSec-protected routes have no real protection.
Jellyfin is explicitly excluded from Authentik forward auth (see
[Authentik SSO runbook](authentik.md)).

## llmcord

llmcord is blocked on out-of-band `llmcord-secrets`; it is not deployed in
the cluster. The IngressRoute for it remains in Git but has no live app.

## NetworkPolicy Kustomization

The standalone network-policy Kustomization is not applied. It assumes
CrowdSec/authentik namespaces, which are not deployed. Namespace-scoped
NetworkPolicies for the deployed apps are applied directly; see the
[NetworkPolicy map](networkpolicy.md) and audit report for the known
kube-router quirks.

## Jellyfin Live TV

- Only the sports subset (557 channels from iptv-org) is enabled, filtered
  via the Git-managed M3U in
  [`kubernetes/apps/media/sports-playlist/`](../../kubernetes/apps/media/sports-playlist/).
- Many iptv-org channels are geo-blocked or dead upstream.
- Upstream HLS sources are partly broken: the NFL Channel (JWT endpoints
  return HTTP 414) was replaced by "ESPN 2 (NFL)" via the stream proxy; the
  Sky Sports NFL streams return 403; the NFL Channel Pluto source is
  broken. See [Jellyfin Live TV runbook](jellyfin-live-tv.md).

## Homepage secret scope

The Homepage Secret contains only the five API keys that are available
(Jellyfin, Radarr, Sonarr, Prowlarr, Lidarr). Seerr, Tdarr, qBittorrent,
slskd, Grafana, etc. have no API keys, so their widgets do not appear;
their service cards remain as links.

## Dashboard widgets hitting dead external endpoints

Several Homepage widget URLs pointed at retired or unreachable services
(old Docker/Portainer/NPM/Readarr/CrowdSec hosts, dead Proxmox API
endpoints). These were removed from the config in 2026-12-22; see
[`kubernetes/apps/homepage/config.yaml`](../../kubernetes/apps/homepage/config.yaml).

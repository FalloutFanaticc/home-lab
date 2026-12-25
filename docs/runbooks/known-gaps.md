# Known gaps

Known, accepted limitations of the current RKE2 test cluster. These are not
fixed automatically; they are documented so they are not mistaken for
verified functionality.

## CrowdSec middleware

Authentik is deployed on the RKE2 test cluster and enforces forward auth on
the browser admin UIs (see [Authentik SSO runbook](authentik.md)). CrowdSec
is still not deployed here, so its `crowdsec-bouncer` Middleware remains an
allow-all stub on the RKE2 test cluster. Jellyfin and Seerr are explicitly
excluded from Authentik forward auth.

## llmcord

llmcord is blocked on out-of-band `llmcord-secrets`; it is not deployed in
the cluster. The IngressRoute for it remains in Git but has no live app.

## NetworkPolicy Kustomization

The standalone network-policy Kustomization is not applied. It assumes a
CrowdSec namespace, which is not deployed. Namespace-scoped
NetworkPolicies for the deployed apps are applied directly; see the
[NetworkPolicy map](networkpolicy.md) and audit report for the known
kube-router quirks. Authentik now has its own NetworkPolicy set in
`kubernetes/apps/network-policies/authentik.yaml`, applied via the RKE2
network-policy overlay.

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

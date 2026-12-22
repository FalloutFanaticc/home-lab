# Homepage

**Definition:** [Homepage](https://gethomepage.dev) is a self-hosted application dashboard.
**Use:** one start page that links every homelab service with live widgets (system resources, Kubernetes, media apps).

Homepage is deployed independently from the monitoring stack in the `homepage` namespace.

## Deployment

- Image is pinned to `ghcr.io/gethomepage/homepage:v2.9.1`.
- Flux manages the ConfigMap, Deployment, Service, ServiceAccount, and read-only cluster discovery permissions (decryption via the `sops-age` secret).
- NodePort `30005` is exposed on the RKE2 nodes; the Traefik routes are [`homepage.home.lab`](https://homepage.home.lab) and the `*.homelab` alias (LAN HTTPS via the `lan-tls` Kustomization).
- No Docker socket is mounted. Docker-backed Portainer cards were removed along with the other retired widgets (Readarr, Npmplus, Portainer, CrowdSec) when the config was rebuilt for the current cluster.
- Kubernetes Ingress discovery is enabled. The Homepage ServiceAccount can list namespaces, pods, nodes, Ingresses, and metrics; it cannot modify cluster resources.
- Runtime logs use an ephemeral `emptyDir`; dashboard configuration is declarative in this directory.

## Secrets

`homepage-secret.yaml` is the SOPS-encrypted Secret (committed to Git; plaintext never is). It contains only the five API keys that are available today:

- `HOMEPAGE_VAR_JELLYFIN_KEY`
- `HOMEPAGE_VAR_RADARR_KEY`
- `HOMEPAGE_VAR_SONARR_KEY`
- `HOMEPAGE_VAR_PROWLARR_KEY`
- `HOMEPAGE_VAR_LIDARR_KEY`

`homepage-secret.example.yaml` lists the same key names with placeholders.

Widgets that need missing credentials (Seerr, Tdarr, qBittorrent, slskd, Grafana, etc.) degrade gracefully: the service card remains, the widget is simply absent.

## Service links

Services without a widget credential are listed as links only (Jellyfin, Radarr, Sonarr, Prowlarr, Lidarr have API-key widgets; Seerr, Tdarr, qBittorrent, slskd, Grafana, Prometheus, Loki, Pi-hole, SearXNG, Cockpit, Rancher, Vaultwarden, Proxmox VE, Proxmox Backup Server, Stream proxy, Homepage are link cards).

## Access and migration

- NodePort: `http://192.168.0.66:30005` or `http://192.168.0.67:30005`.
- Keep the old Docker Homepage container running until the K3s dashboard, service widgets, and reverse-proxy route have been verified.
- Do not delete `/opt/homepage/config` or the old container during initial validation.
- The old Open-Meteo widget used placeholder coordinates and is omitted. The resources and Kubernetes cluster widgets are retained.

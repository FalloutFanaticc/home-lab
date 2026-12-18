# Applications

Application manifests are grouped by purpose. Each workload should have a Kustomize entry point and explicit resource, storage, secret, health-check, ingress, and backup requirements.

A directory or manifest is not proof of deployment. Check the corresponding Flux Kustomization, Kubernetes Deployment/StatefulSet, PVC, and service health before documenting a workload as operational.

## Directory tree

```
kubernetes/apps/
├── homepage/          → Homepage dashboard
├── llmcord/           → Discord LLM bot
├── media/             → media stack
│   ├── arr/           → Prowlarr/Sonarr/Radarr/Lidarr/FlareSolverr
│   ├── downloader/    → qBittorrent + slskd behind Gluetun
│   ├── group6/        → remaining legacy media services (not started)
│   ├── jellyfin/      → media server
│   ├── seerr/         → media request portal
│   └── tdarr/         → transcoding automation
├── monitoring/        → Prometheus/Grafana/Loki/Alertmanager
├── network-policies/  → NetworkPolicies for the app namespaces
├── personal/          → personal services
│   └── vaultwarden/   → password manager
└── utilities/         → utility apps
    └── drawio/        → diagram editor
```

## Services

| Directory | Definition | What it is used for |
|---|---|---|
| [`homepage/`](homepage/) | [Homepage](http://homepage.home.lab) dashboard | One start page for every homelab service, with live status widgets |
| [`llmcord/`](llmcord/) | Discord bot front end for LLMs | Chat with local or cloud models from Discord |
| [`media/`](media/) | Media stack | Libraries, downloads, requests, and playback |
| [`media/arr/`](media/arr/) | Indexer/library automation (`*arr` suite) + FlareSolverr | Finding releases and organizing movies, TV, and music |
| [`media/downloader/`](media/downloader/) | qBittorrent and slskd behind Gluetun VPN | Acquiring content over torrent and Soulseek |
| [`media/group6/`](media/group6/) | Remaining legacy media services | Defined for cutover; not started |
| [`media/jellyfin/`](media/jellyfin/) | [Jellyfin](http://jellyfin.home.lab) media server | Watching/streaming movies, TV, books, music with hardware transcoding |
| [`media/seerr/`](media/seerr/) | [Seerr](http://seerr.home.lab) request portal | Requesting media and discovering what is available |
| [`media/tdarr/`](media/tdarr/) | [Tdarr](http://tdarr.home.lab) transcoder | Automatically re-encoding the media libraries |
| [`monitoring/`](monitoring/) | Observability stack | Metrics, dashboards, logs, and alerts for the cluster |
| [`network-policies/`](network-policies/) | Namespace NetworkPolicies | Default-deny plus explicit allow-lists for app traffic |
| [`personal/`](personal/) | Personal services | Placeholder for personal apps |
| [`personal/vaultwarden/`](personal/vaultwarden/) | [Vaultwarden](https://vault.fanaticc.duckdns.org) password manager | Bitwarden-compatible vault for browser/mobile/desktop clients |
| [`utilities/`](utilities/) | Utility apps | Small helper applications |
| [`utilities/drawio/`](utilities/drawio/) | [draw.io](http://drawio.home.lab) diagram editor | Viewing/editing the architecture diagrams |

## Edge authentication

Admin web UIs are protected by Traefik forward auth against Authentik: each namespace with protected IngressRoutes carries an `authentik-forwardauth.yaml` (forward-auth Middleware, ExternalName Service to the outpost, and the `/outpost.goauthentik.io` route). Jellyfin and Seerr are excluded; see [`docs/runbooks/authentik.md`](../../docs/runbooks/authentik.md).

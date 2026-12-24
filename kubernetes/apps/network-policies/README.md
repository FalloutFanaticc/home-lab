# Network policies

**Definition:** the NetworkPolicy bundles for the application namespaces, applied by Flux with the apps they belong to.
**Use:** keep every app namespace default-deny and open only the traffic each workload actually needs (ingress from Traefik/Homepage, DNS egress, specific app-to-app flows).

Files:

- [`media.yaml`](media.yaml) - `media` namespace (Jellyfin/arr/Seerr/Navidrome/Cleanuparr/Checkrr/Muxarr).
- [`downloaders.yaml`](downloaders.yaml) - `downloaders` namespace (qBittorrent/slskd/Gluetun).
- [`monitoring.yaml`](monitoring.yaml) - `monitoring` namespace.
- [`homepage.yaml`](homepage.yaml) - `homepage` namespace.
- [`llmcord.yaml`](llmcord.yaml) - `llmcord` namespace.
- [`crowdsec.yaml`](crowdsec.yaml) - `crowdsec` namespace.
- [`authentik.yaml`](authentik.yaml) - `authentik` namespace.

See [`docs/runbooks/networkpolicy.md`](../../../docs/runbooks/networkpolicy.md) for the enforcement model (K3s kube-router) and the non-obvious rules before editing.

# Traefik

**Definition:** the cluster ingress/edge reverse proxy, provided by K3s as a bundled Helm chart.
**Use:** terminates public TLS (`websecure`) and serves the LAN `web` entrypoint for every `*.home.lab` IngressRoute.

[`helmchartconfig-traefik.yaml`](helmchartconfig-traefik.yaml) customizes the K3s-installed Traefik:

- ACME resolver `le` with DuckDNS DNS-01 (`*.fanaticc.duckdns.org` wildcard; per-host certs cannot validate for sub-subdomains).
- CrowdSec bouncer plugin (`crowdsecBouncer`) and access logging with real client IPs.
- Trusted forwarded-header sources and `externalTrafficPolicy: Local`.
- ACME storage on the Git-managed [`traefik-acme` PVC](acme-pvc.yaml).

Middleware CRs must live in the same namespace as the IngressRoute that uses them (cross-namespace is disabled): the media/monitoring copies are in `kubernetes/apps/media/middlewares.yaml` and the `authentik` namespace's in `kubernetes/infrastructure/authentik/middlewares.yaml`.

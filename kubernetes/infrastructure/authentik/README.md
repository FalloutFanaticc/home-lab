# Authentik

**Definition:** an open-source identity provider (SSO, OIDC/SAML/proxy providers).
**Use:** single sign-on and forward auth for the homelab admin web UIs.

- Public admin UI: `https://authentik.fanaticc.duckdns.org` (TLS via Traefik ACME wildcard).
- Forward-auth browser flows: `http://auth.home.lab` (must share the `home.lab` cookie domain).
- Deployed from the [Authentik Helm chart](helmrelease.yaml) with its own PostgreSQL; secrets are SOPS-encrypted in [`secrets.yaml`](secrets.yaml).
- The forward-auth provider/application/outpost wiring is declared in [`blueprint-configmap.yaml`](blueprint-configmap.yaml) and applied automatically at startup.
- Routing and edge protection: [`ingressroute.yaml`](ingressroute.yaml), [`middlewares.yaml`](middlewares.yaml).

Full procedure (first login, protecting a new app, Jellyfin SSO plugin note, troubleshooting): [`docs/runbooks/authentik.md`](../../../docs/runbooks/authentik.md).

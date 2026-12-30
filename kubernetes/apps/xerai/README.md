# Xerai (AI Studio app)

**Definition:** Xerai is a client-side AI app (HTML/JS) from github.com/XeroChunks/XerAI. Served statically via non-root `nginxinc/nginx-unprivileged` on RKE2 (port 8080), isolated with a default-deny NetworkPolicy.

**Use:** publicly accessible AI assistant at `xerai.fanaticc.duckdns.org`; LAN access at `xerai.home.lab`.

## Workload

| App | Image | Service / DNS |
|---|---|---|
| Xerai | static from `XeroChunks/XerAI` (cloned at start) | `xerai:8080`, `xerai.home.lab`, public: `xerai.fanaticc.duckdns.org` |

## Build and push the image

None needed — the init container clones the repo and serves the static files via nginx-unprivileged.

## Public access (DuckDNS)

`xerai.fanaticc.duckdns.org` is forwarded like Navidrome: the router sends WAN 80/443 to the cluster, Traefik serves the host on `websecure` with the default TLSStore wildcard cert (`*.fanaticc.duckdns.org`, cert-manager/DuckDNS DNS-01), and `xerai-http-redirect` 302s plain HTTP to HTTPS. The public route uses security-headers + rate-limit-general but **not** authentik-forwardauth or crowdsec-bouncer. The LAN route `xerai.home.lab` keeps plain HTTP. See `docs/runbooks/public-edge.md`.

## Hardening

- Runs as non-root (`runAsUser: 101`), `readOnlyRootFilesystem`, all capabilities dropped, no privilege escalation, RuntimeDefault seccomp.
- Default-deny NetworkPolicy: ingress only from Traefik (8080), egress only DNS + public internet (443/80, needed for the startup clone).

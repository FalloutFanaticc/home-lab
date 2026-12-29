# Xerai (AI Studio app)

**Definition:** Xerai is a client-side AI app (HTML/JS) from github.com/XeroChunks/XerAI. Served statically via nginx on RKE2.

**Use:** publicly accessible AI assistant at `xerai.fanaticc.duckdns.org`; LAN access at `xerai.home.lab`.

## Workload

| App | Image | Service / DNS |
|---|---|---|
| Xerai | `ghcr.io/xerochunks/xerai:latest` | `xerai:80`, `xerai.home.lab`, public: `xerai.fanaticc.duckdns.org` |

## Build and push the image

```bash
cd /path/to/XeroChunks/XerAI
docker build -t ghcr.io/xerochunks/xerai:latest -f ../home-lab-src/kubernetes/apps/xerai/Dockerfile .
docker push ghcr.io/xerochunks/xerai:latest
```

The image must be public on GHCR (or add an imagePullSecret to the `xerai` namespace) so the RKE2 nodes can pull it.

## Public access (DuckDNS)

`xerai.fanaticc.duckdns.org` is forwarded like Navidrome: the router sends WAN 80/443 to the cluster, Traefik serves the host on `websecure` with the default TLSStore wildcard cert (`*.fanaticc.duckdns.org`, cert-manager/DuckDNS DNS-01), and `xerai-http-redirect` 302s plain HTTP to HTTPS. The public route uses security-headers + rate-limit-general but **not** authentik-forwardauth or crowdsec-bouncer. The LAN route `xerai.home.lab` keeps plain HTTP. See `docs/runbooks/public-edge.md`.

## Notes

- `crowdsec-bouncer` is intentionally omitted: `${CROWDSEC_BOUNCER_KEY}` fails Traefik's regex validation and blocks the websecure router (same root cause as the immich HTTPS 404).
- Port 80 must be forwarded on OpnSense for the HTTP→HTTPS redirect to work externally; port 443 is already open.

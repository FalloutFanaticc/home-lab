# ddns-updater

**Definition:** [qdm12/ddns-updater](https://github.com/qdm12/ddns-updater) keeps a DNS record pointed at the current public IP.
**Use:** publishes the DuckDNS A record for `fanaticc.duckdns.org` so the public Traefik edge stays reachable when the WAN IP changes.

- Runs as a Deployment in `kube-system`; ClusterIP only (no ingress).
- The DuckDNS token is read from the out-of-band `duckdns-token` Secret (also used by Traefik's ACME DNS-01).
- Configured IPv4-only on purpose: node IPv6 addresses are rotating temporary SLAAC addresses (see [`docs/runbooks/public-edge.md`](../../../docs/runbooks/public-edge.md)).
- Network policy: [`kubernetes/infrastructure/kube-system/netpol.yaml`](../kube-system/netpol.yaml).

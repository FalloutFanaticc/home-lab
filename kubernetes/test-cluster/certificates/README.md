# Wildcard TLS for the RKE2 test cluster

cert-manager issues `*.fanaticc.duckdns.org` through the DuckDNS DNS-01
webhook, and Traefik consumes the resulting Secret as its default TLS
certificate.

- **Webhook**: `csp33/cert-manager-duckdns-webhook` 1.1.3 in `cert-manager`,
  group `acme.duckdns.org`. It reads the token from the existing
  `duckdns-token` Secret (key `token`) - never from Git.
- **ClusterIssuers** (rendered by the chart): `duckdns-letsencrypt-prod` and
  `duckdns-letsencrypt-staging`.
- **Certificate** `duckdns-wildcard` (`kube-system`) → Secret
  `duckdns-wildcard-tls`.
- **TLSStore** `default` (`kube-system`) makes that Secret Traefik's default
  certificate, so any IngressRoute with `tls: {}` picks it up automatically.
- **Renewal**: cert-manager renews 30 days before expiry and rewrites the
  Secret; Traefik reloads it from the TLSStore.

Only the wildcard name is requested: the apex would need a second TXT value
at the same `_acme-challenge` name, and DuckDNS keeps a single TXT record.

## Bootstrap secret (out of band, never in Git)

```sh
kubectl -n cert-manager create secret generic duckdns-token \
  --from-literal=token=<duckdns-token>
```

This directory is synced by the `test-certificates` Flux Kustomization in
`kubernetes/test-cluster/flux-sync.yaml`.

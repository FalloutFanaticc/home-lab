# Rancher on the RKE2 test cluster

Scope: the parallel RKE2 **test** cluster (VMs 126/127/128), never the
production placeholders and never the stopped rollback K3s VMs.

- `cert-manager.yaml` — jetstack chart 1.22.0, CRDs enabled. Required by the
  Rancher chart for its self-signed ingress certificate.
- `rancher.yaml` — Rancher 2.16.0 (stable), single replica, Traefik ingress,
  `ingress.tls.source=rancher`, hostname `rancher.home.lab`.
- `../flux-sync.yaml` — GitRepository + the two Flux Kustomizations
  (`test-storage`, `test-rancher`). Bootstrap once with `kubectl apply`;
  afterwards Flux reconciles from `main`.

## Access

`*.home.lab` currently resolves to the planned production IPs, so for the
test cluster add a hosts entry (or use `curl --resolve`):

```
192.168.0.80 rancher.home.lab
```

TLS is self-signed (Rancher-generated), so browsers warn.

## Bootstrap password

Never committed. The chart generates it into `rancher-bootstrap-secret`:

```sh
kubectl -n cattle-system get secret rancher-bootstrap-secret \
  -o jsonpath='{.data.password}' | base64 -d
```

## Storage

`local-path` (OCI chart 0.0.39) is unsuspended only on the test cluster via a
Kustomization patch. It is node-local storage; Rancher's server state lives in
etcd/CRDs, and the custom-logos PVC is the chart's only persistent volume.

## Cutover

At production cutover, move this directory under the shared
`kubernetes/infrastructure` tree and point it at the production cluster; the
hostname already matches the production DNS name.

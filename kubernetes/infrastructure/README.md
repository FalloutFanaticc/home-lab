# Cluster infrastructure

This directory contains cluster-wide dependencies reconciled by Flux: storage integration, controllers, the identity provider, and shared configuration.

## Directory tree

```
kubernetes/infrastructure/
├── authentik/       → identity provider + forward auth
├── configs/         → CoreDNS override
├── controllers/     → (see README)
├── ddns-updater/    → DuckDNS A-record updater
├── default-denied/  → baseline NetworkPolicies for `default`
├── kube-system/     → NetworkPolicies for system namespaces
├── security/        → CrowdSec
├── storage/         → NFS CSI
│   └── nfs-csi/
└── traefik/         → HelmChartConfig for K3s Traefik
```

## Services

| Path | Definition | What it is used for |
|---|---|---|
| [`authentik/`](authentik/) | [Authentik](https://authentik.fanaticc.duckdns.org) identity provider (Helm 2026.11.0 + PostgreSQL) | SSO login and forward auth for admin web UIs; see [`docs/runbooks/authentik.md`](../../docs/runbooks/authentik.md) |
| [`configs/`](configs/) | CoreDNS custom configuration | Forwards `home.lab` lookups to the LAN resolver (192.168.0.42) |
| [`controllers/`](controllers/) | Controller manifests | Cluster-level controllers not provided by K3s |
| [`ddns-updater/`](ddns-updater/) | [ddns-updater](https://github.com/qdm12/ddns-updater) | Publishes the DuckDNS A record for the public hostname |
| [`default-denied/`](default-denied/) | Baseline NetworkPolicies for `default` | Default-deny plus DNS/API egress for debug pods |
| [`kube-system/`](kube-system/) | NetworkPolicies for system namespaces | Default-deny for kube-system, DNS/metrics/ddns allows |
| [`security/`](security/) | CrowdSec (LAPI, agent DaemonSet, AppSec) | Detects and bans abusive traffic against the edge |
| [`storage/nfs-csi/`](storage/nfs-csi/) | NFS CSI driver + StorageClasses | Dynamic persistent volumes from the Proxmox NFS host (`192.168.0.35`) |
| [`traefik/`](traefik/) | HelmChartConfig for the K3s-bundled Traefik | ACME/DuckDNS TLS, CrowdSec plugin, access logs, trusted proxies |

## Storage

The NFS server is the Proxmox host at `192.168.0.35`; storage availability therefore depends on that host and its exported filesystem. The current export path is `/` - broader than necessary; see [`docs/architecture.md`](../../docs/architecture.md).

Check live HelmRelease and controller status before treating a manifest as installed. Keep K3s-provided components such as Flannel and CoreDNS distinct from separately managed controllers.

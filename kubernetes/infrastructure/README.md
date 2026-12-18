# Cluster infrastructure

This directory contains cluster-wide dependencies reconciled by Flux: storage integration, controllers, the identity provider, and shared configuration.

## Components

| Path | What it provides |
|---|---|
| `storage/nfs-csi/` | NFS CSI driver and the `nfs-kubernetes` / `nfs-media` StorageClasses, backed by the Proxmox host at `192.168.0.35` |
| `configs/coredns-custom.yaml` | CoreDNS forwarding for `home.lab` to the LAN resolver |
| `security/` | CrowdSec (LAPI, agent DaemonSet, AppSec) Helm release |
| `authentik/` | Authentik identity provider, forward-auth blueprint, public HTTPS route, SOPS-encrypted secrets |
| `traefik/` | HelmChartConfig for the K3s-bundled Traefik (ACME/DuckDNS, CrowdSec plugin, access logs) |
| `ddns-updater/` | DuckDNS A-record updater |
| `default-denied/`, `kube-system/` | Baseline NetworkPolicies for system namespaces |

The NFS server is the Proxmox host at `192.168.0.35`; storage availability therefore depends on that host and its exported filesystem. The current export path is `/` - broader than necessary; see `docs/architecture.md`.

Check live HelmRelease and controller status before treating a manifest as installed. Keep K3s-provided components such as Flannel and CoreDNS distinct from separately managed controllers.

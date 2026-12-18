# Homelab

Declarative infrastructure for a personal homelab built on Proxmox VE, NixOS, K3s, and Flux GitOps.

## Architecture

| Layer | Implementation |
|---|---|
| Virtualization | Three Proxmox VE hosts (grayson, pve, steamdeck) |
| Guest operating systems | NixOS |
| Workload orchestration | Three-node K3s cluster with embedded etcd (HA) |
| GitOps | Flux CD tracking `main` over HTTPS |
| Persistent storage | NFS CSI |
| Secret encryption | SOPS with age |
| Identity / SSO | Authentik (forward auth for admin UIs) |
| Edge | Traefik with Let's Encrypt wildcard TLS, CrowdSec |
| Monitoring baseline | Prometheus, Grafana, Loki, Alloy, Alertmanager |
| Backup | Restic |

The K3s cluster has three server/control-plane nodes with embedded etcd
(quorum 2/3). Any single node loss is tolerated; see
[`docs/architecture.md`](docs/architecture.md) and
[`docs/runbooks/dr-rebuild.md`](docs/runbooks/dr-rebuild.md).

## Repository layout

- [`nixos/`](nixos/): NixOS guest configuration.
- [`kubernetes/`](kubernetes/): Flux-managed cluster infrastructure and applications.
- [`gitops/flux/`](gitops/flux/): Flux operations and reconciliation guidance.
- [`backup/`](backup/): backup scope, Restic, and restore procedures.
- [`docs/`](docs/): current architecture and operational documentation.
- [`secrets/`](secrets/): secret-handling policy.
- [`scripts/`](scripts/): validation and maintenance helpers.

Historical Proxmox/Compose migration documentation is kept in the separate
[Homelab-Documentation repository](https://github.com/FalloutFanaticc/Homelab-Documentation).

## Working rules

Development, publication, and operational rules for this repository are in
[`AGENTS.md`](AGENTS.md).

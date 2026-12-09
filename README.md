# Homelab

Declarative infrastructure for a personal homelab built on Proxmox VE, NixOS, K3s, and Flux GitOps.

This repository is the active desired-state source for the current environment. It contains operating-system configuration and Kubernetes resources, not application data or plaintext credentials. A manifest in Git is not proof that a workload is deployed or healthy.

## Architecture

| Layer | Implementation |
|---|---|
| Virtualization | Two Proxmox VE hosts |
| Guest operating systems | NixOS |
| Workload orchestration | Two-node K3s cluster |
| GitOps | Flux CD tracking `main` |
| Persistent storage | NFS CSI |
| Secret encryption | SOPS with age |
| Monitoring baseline | Prometheus, Grafana, Loki |
| Backup | Restic; current scope and limitations are documented below |

The K3s cluster has one server/control-plane node and one worker. It is **not highly available**. Loss of the server interrupts Kubernetes API availability until recovery.

## Repository layout

- `nixos/`: NixOS guest configuration.
- `kubernetes/`: Flux-managed cluster infrastructure and applications.
- `gitops/flux/`: Flux operations and reconciliation guidance.
- `backup/`: backup scope, Restic, and restore procedures.
- `docs/`: current architecture and operational documentation.
- `secrets/`: secret-handling policy.
- `scripts/`: validation and maintenance helpers.

Historical Proxmox/Compose migration documentation was moved to the separate [Homelab-Documentation repository](https://github.com/FalloutFanaticc/Homelab-Documentation). It is sanitized historical reference, not current desired state.

## Operational caveats

- Kubernetes storage depends on the Proxmox-hosted NFS export and its network path.
- The current Restic repository is stored on the same physical storage device as its source. It is not an independent backup against host or disk failure.
- Complete PVC coverage, application-consistent database backups, and an off-host/off-site copy remain recovery requirements.
- Keep the age private key outside Git and the Nix store, with a separate secure recovery copy.
- Keep the legacy Docker monitoring stack until the Kubernetes replacement's targets, dashboards, logs, and notifications have been verified.

## Change and deployment policy

Validate Nix, YAML, and Kustomize changes before deployment. Flux reconciliation is a deployment mechanism: changes merged to `main` may be applied automatically. NixOS changes require a separate controlled rebuild on the intended guest.

Never commit plaintext credentials, private keys, Kubernetes join tokens, kubeconfigs, Restic passwords, real `.env` files, or application data. Commit Kubernetes Secret manifests only when encrypted with SOPS.

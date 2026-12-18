# Homelab

Declarative infrastructure for a personal homelab built on Proxmox VE, NixOS, K3s, and Flux GitOps.

This is the active desired-state repository. It contains operating-system configuration and Kubernetes resources, not application data or plaintext credentials. A manifest in Git is not proof that a workload is deployed or healthy.

**Public repository notice:** operational configuration includes private RFC1918 addresses, host roles, filesystem UUIDs, and service topology. These values are not public Internet addresses or credentials, but they reveal details about the internal network. Review this exposure before adding further infrastructure details.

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
| Backup | Restic; current scope and limitations are documented below |

The K3s cluster has three server/control-plane nodes with embedded etcd
(quorum 2/3). Any single node loss is tolerated; see
`docs/architecture.md` and `docs/runbooks/dr-rebuild.md`.

## Repository layout

- `nixos/`: NixOS guest configuration.
- `kubernetes/`: Flux-managed cluster infrastructure and applications.
- `gitops/flux/`: Flux operations and reconciliation guidance.
- `backup/`: backup scope, Restic, and restore procedures.
- `docs/`: current architecture and operational documentation.
- `secrets/`: secret-handling policy.
- `scripts/`: validation and maintenance helpers.

Historical Proxmox/Compose migration documentation remains in the separate [Homelab-Documentation repository](https://github.com/FalloutFanaticc/Homelab-Documentation). It is sanitized historical reference, not current desired state.

## Operational caveats

- Kubernetes storage depends on the Proxmox-hosted NFS export and its network path. The current StorageClass points at the root export; replace this with a dedicated, least-privilege export after a tested migration.
- The current Restic repository is stored on the same physical storage device as its source. It is not an independent backup against host or disk failure.
- Complete PVC coverage, application-consistent database backups, and an off-host/off-site copy remain recovery requirements.
- Keep the age private key outside Git and the Nix store, with a separate secure recovery copy.
- The K3s worker token is provisioned out-of-band at `/etc/rancher/k3s/token`; never commit it.
- Keep the legacy Docker monitoring stack until the Kubernetes replacement's targets, dashboards, logs, and notifications have been verified.

## Change and deployment policy

Pull requests and pushes are checked by GitHub Actions for Nix evaluation, formatting, and Kustomize build validity. Flux reconciliation is a deployment mechanism: changes merged to `main` may be applied automatically. NixOS changes require a separate controlled rebuild on the intended guest.

Never commit plaintext credentials, private keys, Kubernetes join tokens, kubeconfigs, Restic passwords, real `.env` files, or application data. Commit Kubernetes Secret manifests only when encrypted with SOPS.

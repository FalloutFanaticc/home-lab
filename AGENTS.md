# Repository working rules

- Treat this repository as active desired-state source code.
- Do not connect to, modify, restart, or rebuild remote infrastructure as part of repository-only edits.
- Do not add retired Proxmox/Compose migration snapshots here. Historical documentation belongs in the separate Homelab-Documentation repository.
- Never commit plaintext credentials, private keys, Kubernetes join tokens, kubeconfigs, Restic passwords, or real .env files. Encrypted SOPS files may be committed.
- Do not claim a VM, workload, GitOps controller, or backup job is deployed merely because a directory or manifest exists.
- Keep hardware-generated NixOS configuration specific to each host and review it before committing.
- Persistent application data must remain outside the Git repository and have a documented backup and restore path.
- Prefer small, reviewable changes. Validate Nix, YAML, and Kustomize before deployment when the required tooling is available.

## Publication notice

This is a public repository. Operational configuration includes private
RFC1918 addresses, host roles, filesystem UUIDs, and service topology. These
values are not public Internet addresses or credentials, but they reveal
details about the internal network. Review this exposure before adding further
infrastructure details.

## Validity and disclaimers

This is the active desired-state repository. It contains operating-system
configuration and Kubernetes resources, not application data or plaintext
credentials. A manifest in Git is not proof that a workload is deployed or
healthy.

## Operational caveats

- Kubernetes storage depends on the Proxmox-hosted NFS export and its network
  path. The current StorageClass points at the root export; replace this with a
  dedicated, least-privilege export after a tested migration.
- The current Restic repository is stored on the same physical storage device
  as its source. It is not an independent backup against host or disk failure.
- Complete PVC coverage, application-consistent database backups, and an
  off-host/off-site copy remain recovery requirements.
- Keep the age private key outside Git and the Nix store, with a separate
  secure recovery copy.
- The K3s join token is provisioned out-of-band at `/etc/rancher/k3s/token`;
  never commit it.
- Keep the legacy Docker monitoring stack until the Kubernetes replacement's
  targets, dashboards, logs, and notifications have been verified.

## Change and deployment policy

Pull requests and pushes are checked by GitHub Actions for Nix evaluation,
formatting, and Kustomize build validity. Flux reconciliation is a deployment
mechanism: changes merged to `main` may be applied automatically. NixOS changes
require a separate controlled rebuild on the intended guest.

Never commit plaintext credentials, private keys, Kubernetes join tokens,
kubeconfigs, Restic passwords, real `.env` files, or application data. Commit
Kubernetes Secret manifests only when encrypted with SOPS.

## Historical documentation

The separate
[Homelab-Documentation repository](https://github.com/FalloutFanaticc/Homelab-Documentation)
is sanitized historical reference, not current desired state.

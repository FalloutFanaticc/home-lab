# Architecture

> This is a public repository. Operational configuration contains real RFC1918 addresses and host-specific identifiers. These are not Internet-routable addresses or credentials, but they disclose internal topology. Do not add public IPs, DNS names, credentials, private keys, tokens, or sensitive application data.

## Responsibility boundaries

- **Proxmox VE** provides the physical-host hypervisor and manages VM lifecycle, virtual hardware, and VM isolation.
- **NixOS** configures the Linux guest operating systems.
- **K3s** provides the Kubernetes control plane and workload orchestration inside the VMs.
- **containerd** runs containers under K3s.
- **Flux CD** reconciles Kubernetes resources from this repository over anonymous HTTPS.
- **NFS CSI** provisions persistent volumes from the NFS export hosted on Proxmox.
- **SOPS + age** encrypt Kubernetes Secret manifests stored in Git.
- **Restic** backs up the currently configured Kubernetes data path; its present destination is not independent of the source disk.

## Current topology

| Node | Address | Kubernetes role |
|---|---:|---|
| `control` | `192.168.0.66` | K3s server / etcd member (VM 121 on grayson) |
| `worker` | `192.168.0.67` | K3s server / etcd member (VM 123 on pve) |
| `server3` | `192.168.0.68` | K3s server / etcd member (VM 124 on steamdeck) |
| Proxmox/NFS host | `192.168.0.35` | Hypervisor and NFS export |

The cluster runs K3s v1.35.10+k3s1 on NixOS 26.05 (last recorded verification: 2026-12-18, live). Flux tracks this repository's `main` branch.

This is an **HA control plane**: all three nodes are K3s servers with embedded etcd (quorum 2/3), so any single member loss is tolerated. It has not always been this way - the cluster started as a single server plus one agent and was converted on 2026-12-13; see `docs/runbooks/dr-rebuild.md`.

## Storage

The NFS CSI driver is configured to use the Proxmox NFS host at `192.168.0.35`, export path `/`, and NFSv4.1. Exporting the root of a host filesystem is broader than necessary. Replace it with a dedicated, least-privilege export containing only Kubernetes persistent data, then update the StorageClass and verify mounts before removing the old export.

Do not assume that a PVC is backed up merely because it is on NFS. PVC data and databases require explicit backup coverage and restore tests.

## Monitoring

The deployed monitoring baseline includes Prometheus, Grafana, Loki, Grafana Alloy, Alertmanager, node-exporter, cAdvisor, kube-state-metrics, blackbox-exporter, pushgateway, a Proxmox (pve) exporter, and a read-only security-audit CronJob-style Deployment. All of these were observed running on 2026-12-18.

The previous Docker monitoring stack is retained during migration and must not be removed until parity and recovery are verified.

## Identity and SSO

Authentik (`authentik` namespace, `https://authentik.fanaticc.duckdns.org`) is the identity provider. Admin UIs on `*.home.lab` are protected with Traefik forward auth (`authentik-forwardauth` Middleware per namespace) against a domain-level proxy provider; login/callback flows use `http://auth.home.lab` so the session cookie is valid under the `home.lab` cookie domain. Jellyfin and Seerr are deliberately excluded - Jellyfin keeps native/TV clients working (web clients can use the Jellyfin SSO plugin), Seerr has its own accounts. TOTP/MFA for the Authentik admin account is a recommended follow-up. See `docs/runbooks/authentik.md`.

## Backup and recovery

The current Restic job backs up `/mnt/media/kubernetes` to a repository on the same physical storage device. It has a daily 03:30 schedule and retention policy of 7 daily, 4 weekly, and 6 monthly snapshots. A restore test has been performed, but this arrangement does not protect against loss of the host or disk containing both source and repository.

The recovery design still needs an independent backup destination, application-consistent database dumps, a complete inventory of persistent data, and repeatable restore drills.

## Access and secrets

- Flux reads this public repository over HTTPS; no Git deploy key or repository credential is needed.
- Keep the SOPS age private key outside Git and the Nix store, with a separate secure recovery copy.
- The public age recipient in `.sops.yaml` is not a secret.
- The K3s worker expects its join token at `/etc/rancher/k3s/token`. Provision it out-of-band with root-only permissions; never put it in Git, a derivation, or a world-readable NixOS option.
- OpenSSH is enabled on all three nodes. Root login is disabled by NixOS configuration. Key-based access for the administrator account works from the admin workstation (verified 2026-12-18). Password authentication is currently still enabled on at least `worker`; disable it only after key access is confirmed on every node and in every admin account.
- Authentik provides SSO/forward auth for the admin web UIs; see the Identity and SSO section above and `docs/runbooks/authentik.md`.

## Deployment flow

1. Changes are committed to GitHub `main`.
2. Flux detects the new revision over anonymous HTTPS.
3. Flux applies the configured Kustomizations and Helm releases.
4. Kubernetes controllers reconcile the declared workloads.

NixOS changes are separate: they require a NixOS configuration build and controlled rebuild on the relevant VM. Flux does not configure Proxmox or NixOS.

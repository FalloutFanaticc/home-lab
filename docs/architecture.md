> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# Architecture

## Responsibility boundaries

- **Proxmox VE** provides the physical-host hypervisor and manages VM lifecycle, virtual hardware, and VM isolation.
- **NixOS** configures the Linux guest operating systems.
- **K3s** provides the Kubernetes control plane and workload orchestration inside the VMs.
- **containerd** runs containers under K3s.
- **Flux CD** reconciles Kubernetes resources from this repository.
- **NFS CSI** provisions persistent volumes from the NFS export hosted on Proxmox.
- **SOPS + age** encrypt Kubernetes Secret manifests stored in Git.
- **Restic** backs up the currently configured Kubernetes data path; its present destination is not independent of the source disk.

## Current topology

| Node | Address | Kubernetes role |
|---|---:|---|
| `control` | `192.0.2.66` | K3s server/control plane |
| `worker` | `192.0.2.67` | K3s agent |

The cluster runs K3s v1.35.10+k3s1 on NixOS 26.05 (last recorded verification: 2026-12-08). Flux is bootstrapped and reconciles the repository's `main` branch.

This is a two-node cluster, **not an HA control plane**. There is one K3s server. The worker does not provide Kubernetes API quorum or control-plane failover.

## Storage

The NFS CSI driver is installed. Its StorageClass, `nfs-kubernetes`, uses the NFS export from the Proxmox host at `192.0.2.35`. The export is restricted to the Kubernetes node addresses and backs Kubernetes PVCs. This creates a dependency on the Proxmox NFS host, its storage device, and the LAN.

Do not assume that a PVC is backed up merely because it is on NFS. PVC data and databases require explicit backup coverage and restore tests.

## Monitoring

The deployed monitoring baseline includes Prometheus, Grafana, and Loki with persistent volumes. The repository also contains manifests for a Proxmox exporter, Alertmanager, and Grafana Alloy. Treat these additions as pending live verification until their Deployments, targets, log ingestion, and notification path are checked in the cluster.

The previous Docker monitoring stack is retained during migration and must not be removed until parity and recovery are verified.

## Backup and recovery

The current Restic job backs up `/mnt/media/kubernetes` to a repository on the same physical storage device. It has a daily 03:30 schedule and retention policy of 7 daily, 4 weekly, and 6 monthly snapshots. A restore test has been performed, but this arrangement does not protect against loss of the host or disk containing both source and repository.

The recovery design still needs an independent backup destination, application-consistent database dumps, a complete inventory of persistent data, and repeatable restore drills.

## Deployment flow

1. Changes are committed to GitHub `main`.
2. Flux detects the new revision.
3. Flux applies the configured Kustomizations and Helm releases.
4. Kubernetes controllers reconcile the declared workloads.

NixOS changes are separate: they require a NixOS configuration build and controlled rebuild on the relevant VM. Flux does not configure Proxmox or NixOS.

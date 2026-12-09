# Kubernetes

This directory contains the Kubernetes resources reconciled by Flux in the `homelab` cluster.

## Layout

- `clusters/homelab/`: Flux bootstrap resources and cluster-level Kustomizations.
- `infrastructure/`: shared controllers, storage integration, and cluster configuration.
- `apps/`: application workloads grouped by purpose.

## Current cluster

The cluster consists of `control` (`192.168.0.66`, K3s server) and `worker` (`192.168.0.67`, K3s agent). It is not highly available because it has a single control-plane node. These RFC1918 addresses are operational values and are publicly visible in this repository.

Flux tracks `FalloutFanaticc/home-lab` on `main` over anonymous HTTPS. A merge to `main` may be applied automatically; inspect Flux reconciliation status after every deployment-related change.

## Storage and secrets

Persistent volumes use the NFS CSI integration and the `nfs-kubernetes` StorageClass. NFS availability depends on the Proxmox host exporting the share. The current export path is `/`; migrate to a dedicated export containing only Kubernetes data before treating storage isolation as complete.

Encrypted Kubernetes Secret manifests use SOPS with age. Commit only encrypted files. Keep the age private identity outside Git and outside the Nix store.

A manifest or PVC does not provide a backup. Document data coverage, database consistency, and restore procedures for every stateful application.

# Kubernetes

This directory contains the Kubernetes resources reconciled by Flux in the `homelab` cluster.

## Layout

- [`clusters/homelab/`](clusters/homelab/): Flux bootstrap resources and cluster-level Kustomizations.
- [`infrastructure/`](infrastructure/): shared controllers, storage integration, identity provider, and cluster configuration.
- [`apps/`](apps/): application workloads grouped by purpose.

## Current cluster

The cluster consists of three K3s servers with embedded etcd (HA since 2026-12-13): `control` (`192.168.0.66`, VM 121 on grayson), `worker` (`192.168.0.67`, VM 123 on pve), and `server3` (`192.168.0.68`, VM 124 on steamdeck). Any single member loss is tolerated. These RFC1918 addresses are operational values and are publicly visible in this repository.

Flux tracks `FalloutFanaticc/home-lab` on `main` over anonymous HTTPS. A merge to `main` may be applied automatically; inspect Flux reconciliation status after every deployment-related change.

## Storage and secrets

Persistent volumes use the NFS CSI integration and the `nfs-kubernetes` StorageClass. NFS availability depends on the Proxmox host exporting the share. The current export path is `/`; migrate to a dedicated export containing only Kubernetes data before treating storage isolation as complete.

Encrypted Kubernetes Secret manifests use SOPS with age. Commit only encrypted files. Keep the age private identity outside Git and outside the Nix store.

A manifest or PVC does not provide a backup. Document data coverage, database consistency, and restore procedures for every stateful application.

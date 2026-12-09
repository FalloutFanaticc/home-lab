# GitOps

Flux CD is installed in the K3s cluster and reconciles Kubernetes resources from this repository's `main` branch.

GitOps applies to Kubernetes resources only. NixOS guest configuration remains managed through Nix flakes and controlled NixOS rebuilds. Proxmox VM lifecycle remains managed through Proxmox.

A merge to `main` can trigger live cluster changes. Validate Kustomize and encrypted Secret manifests before merging, then inspect Flux Kustomization and HelmRelease status after reconciliation.

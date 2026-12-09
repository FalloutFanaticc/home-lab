> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# Cluster infrastructure

This directory contains cluster-wide dependencies reconciled by Flux, including storage integration, controllers, and shared configuration.

The NFS CSI integration is installed and provides the `nfs-kubernetes` StorageClass. The NFS server is the Proxmox host at `192.0.2.35`; storage availability therefore depends on that host and its exported filesystem.

Check live HelmRelease and controller status before treating a manifest as installed. Keep K3s-provided components such as Flannel and CoreDNS distinct from separately managed controllers.

# NixOS

NixOS is the guest-operating-system layer for the VMs running under Proxmox. The current Kubernetes nodes run NixOS 26.05.

## Hosts

- `hosts/control/`: NixOS VM at `192.168.0.66`, running the K3s server/control plane.
- `hosts/worker/`: NixOS VM at `192.168.0.67`, joined as a K3s agent.
- `modules/common.nix`: shared guest configuration.

These RFC1918 addresses and host roles are visible in this public repository. They are not public Internet addresses.

Both nodes are active cluster members. This is a single-control-plane K3s cluster, not an HA deployment.

## Configuration changes

Before changing a host:
1. Review the host module and generated hardware configuration.
2. Evaluate and build the intended NixOS configuration.
3. Keep a Proxmox snapshot or other rollback path appropriate to the change.
4. Apply the rebuild to one node at a time, preserving control-plane access.
5. Verify networking, SSH, K3s service health, and Kubernetes node readiness.

Do not invent filesystem UUIDs, boot settings, or interface identifiers. Hardware facts must come from the actual VM.

## Secrets and SSH

Keep private SSH keys, K3s tokens, kubeconfigs, age private keys, and service credentials outside Git and the Nix store. Kubernetes application secrets are stored as SOPS-encrypted manifests; the age identity is provisioned separately.

The shared module disables SSH root login. Password authentication is not disabled until administrator public keys are confirmed installed and tested on both hosts. Do not disable password authentication without a tested key-based recovery path.

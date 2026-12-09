> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# NixOS

NixOS is the guest operating-system layer for the VMs running under Proxmox. The current Kubernetes nodes run NixOS 26.05.

## Hosts

- `hosts/control/`: NixOS VM at `192.0.2.66`, running the K3s server/control plane.
- `hosts/worker/`: NixOS VM at `192.0.2.67`, joined as a K3s agent.
- `modules/common.nix`: shared guest configuration.

Both nodes are active cluster members. This is a single-control-plane K3s cluster, not an HA deployment.

## Configuration changes

Before changing a host:
1. Review the host module and generated hardware configuration.
2. Evaluate and build the intended NixOS configuration.
3. Keep a Proxmox snapshot or other rollback path appropriate to the change.
4. Apply the rebuild to one node at a time, preserving control-plane access.
5. Verify networking, SSH, K3s service health, and Kubernetes node readiness.

Do not invent filesystem UUIDs, boot settings, or interface identifiers. Hardware facts must come from the actual VM.

## Secrets

Keep private SSH keys, K3s tokens, kubeconfigs, age private keys, and service credentials outside Git and the Nix store. Kubernetes application secrets are stored as SOPS-encrypted manifests; the age identity is provisioned separately.

> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# homelab cluster

Flux is bootstrapped at `kubernetes/clusters/homelab` and reconciles the repository's `main` branch.

The cluster currently has two K3s nodes:
- `control` at `192.0.2.66`, K3s server/control plane.
- `worker` at `192.0.2.67`, K3s agent.

This is not an HA control plane. There is one server node.

The root Flux Kustomization includes the cluster infrastructure and application Kustomizations. Inspect live Flux status before assuming every manifest has successfully reconciled.

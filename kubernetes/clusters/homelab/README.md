# homelab cluster

Flux is bootstrapped at `kubernetes/clusters/homelab` and reconciles `FalloutFanaticc/home-lab` on its `main` branch over anonymous HTTPS.

The cluster currently has two K3s nodes:
- `control` at `192.168.0.66`, K3s server/control plane.
- `worker` at `192.168.0.67`, K3s agent.

These private addresses are included in operational configuration and are visible because this repository is public.

This is not an HA control plane. There is one server node.

The root Flux Kustomization includes the cluster infrastructure and application Kustomizations. Inspect live Flux status before assuming every manifest has successfully reconciled.

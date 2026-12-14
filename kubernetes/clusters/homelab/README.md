# homelab cluster

Flux is bootstrapped at `kubernetes/clusters/homelab` and reconciles `FalloutFanaticc/home-lab` on its `main` branch over anonymous HTTPS.

The cluster currently has three K3s server nodes with embedded etcd (HA since 2026-12-13), one per Proxmox host:
- `control` at `192.168.0.66` (VM 121 on grayson), K3s server/etcd member.
- `worker` at `192.168.0.67` (VM 123 on pve), K3s server/etcd member.
- `server3` at `192.168.0.68` (VM 124 on steamdeck), K3s server/etcd member.

These private addresses are included in operational configuration and are visible because this repository is public.

This is an HA control plane (etcd quorum 2/3; any single member loss tolerated — verified by controlled stop of server3's k3s on 2026-12-13).

The root Flux Kustomization includes the cluster infrastructure and application Kustomizations. Inspect live Flux status before assuming every manifest has successfully reconciled.

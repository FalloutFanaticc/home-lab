# LoadBalancer (MetalLB)

**Definition:** MetalLB provides a `LoadBalancer` service implementation for bare-metal/LAN Kubernetes.
**Use:** RKE2 does not bundle K3s's klipper-lb ServiceLB, so Traefik's `LoadBalancer` service (edge IP `192.168.0.66`) needs MetalLB.

## Gating (important)

The HelmRelease is `suspend: true` and the CRs live in `cutover/` (outside the Kustomization), so nothing is deployed to the current K3s cluster. At RKE2 cutover (C4–C6):

1. `kubectl apply -k kubernetes/infrastructure/loadbalancer/cutover/`
2. Set `spec.suspend: false` on `HelmRelease/metallb` (commit + Flux reconcile).
3. Verify `kubectl -n metallb-system get pods` and `kubectl get svc -n kube-system traefik` shows `EXTERNAL-IP=192.168.0.66`.

Firewalld must allow `7946/tcp` and `7946/udp` between the three nodes (memberlist) — already in the Ansible `firewalld` role.

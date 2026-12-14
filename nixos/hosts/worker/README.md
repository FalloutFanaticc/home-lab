# worker

Active NixOS VM (VM 123 on pve) and K3s server node — one of three
embedded-etcd members (converted agent → server 2026-12-13; hostname
unchanged so existing workload pinning is unaffected).

- Address: `192.168.0.67`
- OS: NixOS 26.05
- Kubernetes: K3s server (embedded etcd member)
- API endpoint: `https://192.168.0.66:6443` (any member's apiserver works)

These private addresses are present in operational configuration and visible in the public repository.

Verify the node remains `Ready` after NixOS, networking, or K3s changes:

```sh
sudo k3s kubectl get nodes -o wide
```

The worker is a full control-plane/etcd member: the cluster tolerates any single member loss (verified by controlled stop of server3's k3s, 2026-12-13). The join token is read from `/etc/rancher/k3s/token`; provision it out-of-band with root-only permissions. Never commit the token or put it in the Nix store.

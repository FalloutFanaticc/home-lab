# worker

Active NixOS VM joined to the K3s cluster as an agent.

- Address: `192.168.0.67`
- OS: NixOS 26.05
- Kubernetes: K3s agent
- API endpoint: `https://192.168.0.66:6443`

These private addresses are present in operational configuration and visible in the public repository.

Verify the node remains `Ready` after NixOS, networking, or K3s changes:

```sh
sudo k3s kubectl get nodes -o wide
```

The worker does not provide control-plane quorum or API failover. The join token is read from `/etc/rancher/k3s/token`; provision it out-of-band with root-only permissions. Never commit the token or put it in the Nix store.

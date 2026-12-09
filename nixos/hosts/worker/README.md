> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# worker

Active NixOS VM joined to the K3s cluster as an agent.

- Address: `192.0.2.67`
- OS: NixOS 26.05
- Kubernetes: K3s agent

Verify the node remains `Ready` after NixOS, networking, or K3s changes:

```sh
sudo k3s kubectl get nodes -o wide
```

The worker does not provide control-plane quorum or API failover. Keep its K3s server endpoint and join credentials out of public documentation and Git.

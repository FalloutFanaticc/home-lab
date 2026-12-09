# control

Active NixOS VM and K3s server/control-plane node.

- Address: `192.168.0.66`
- OS: NixOS 26.05
- Kubernetes: K3s server
- Cluster API endpoint: `https://192.168.0.66:6443`

This private address is present in operational configuration and visible in the public repository. The cluster has one control-plane node and is not highly available. Preserve access to this VM during maintenance and verify the worker remains connected after changes.

Use the host's generated hardware configuration as the authority for filesystems, boot settings, and devices. Never copy hardware identifiers from another VM.

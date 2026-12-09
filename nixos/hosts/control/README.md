> Publication note: private network addresses and host-specific names in this document have been anonymized. Replace documentation-only values with the private inventory before using any example operationally.

# control

Active NixOS VM and K3s server/control-plane node.

- Address: `192.0.2.66`
- OS: NixOS 26.05
- Kubernetes: K3s server
- Cluster API endpoint: `https://192.0.2.66:6443`

The cluster has one control-plane node and is not highly available. Preserve access to this VM during maintenance and verify the worker remains connected after changes.

Use the host's generated hardware configuration as the authority for filesystems, boot settings, and devices. Never copy hardware identifiers from another VM.

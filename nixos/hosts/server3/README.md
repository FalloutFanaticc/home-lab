# server3

NixOS VM 124 on the `steamdeck` Proxmox host (192.168.0.74), third K3s
server of the embedded-etcd HA cluster (joined 2026-12-13).

- Address: `192.168.0.68` (static, declarative — see `node.nix`)
- OS: NixOS 26.05
- Kubernetes: K3s server (embedded etcd member), API via
  `https://192.168.0.66:6443` (any member's apiserver works; cert SANs
  cover all members — see `nixos/modules/common.nix`)
- Join token: `/etc/rancher/k3s/token`, provisioned out-of-band,
  root-only. Never commit it.

Hardware facts (filesystems/UUIDs) come from the generated
`hardware-configuration.nix` in this directory — never copy them from
another VM.

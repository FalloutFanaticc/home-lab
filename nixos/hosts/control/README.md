# control

Active NixOS VM (VM 121 on grayson) and K3s server node — one of three
embedded-etcd members (HA since 2026-12-13; this node was converted
from embedded SQLite with `clusterInit`, see `docs/runbooks/dr-rebuild.md`).

- Address: `192.168.0.66`
- OS: NixOS 26.05
- Kubernetes: K3s server (embedded etcd member; first server, `clusterInit = true`)
- Cluster API endpoint: `https://192.168.0.66:6443` (any member's apiserver works)

This private address is present in operational configuration and visible in the public repository. The cluster is highly available: control (`192.168.0.66`, grayson), worker (`192.168.0.67`, pve), and server3 (`192.168.0.68`, steamdeck) each run one etcd member and tolerate any single member loss. Preserve access to this VM during maintenance and verify all nodes remain `Ready` after changes.

Use the host's generated hardware configuration as the authority for filesystems, boot settings, and devices. Never copy hardware identifiers from another VM.

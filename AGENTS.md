# Repository working rules

- Treat this repository as active desired-state source code.
- Do not connect to, modify, restart, or rebuild remote infrastructure as part of repository-only edits.
- Do not add retired Proxmox/Compose migration snapshots here. Historical documentation belongs in the separate Homelab-Documentation repository.
- Never commit plaintext credentials, private keys, Kubernetes join tokens, kubeconfigs, Restic passwords, or real .env files. Encrypted SOPS files may be committed.
- Do not claim a VM, workload, GitOps controller, or backup job is deployed merely because a directory or manifest exists.
- Keep hardware-generated NixOS configuration specific to each host and review it before committing.
- Persistent application data must remain outside the Git repository and have a documented backup and restore path.
- Prefer small, reviewable changes. Validate Nix, YAML, and Kustomize before deployment when the required tooling is available.

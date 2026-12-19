# Ansible automation (C2)

Git is the source of truth. Ansible owns OS-level configuration on the
future RHEL guests and the PVE-adjacent host tasks; Flux owns Kubernetes;
GitHub Actions validates everything.

## Structure

```
hosts/ansible/
├── inventory.ini                 # PVE hosts + future RHEL K3s guests
├── group_vars/
│   ├── all.yml                   # non-secret defaults
│   └── rhel_vault.yml            # Ansible Vault: activation key + org ID
├── site.yml                      # main playbook (idempotent)
├── roles/
│   ├── common/                   # users, packages, timezone, journald
│   ├── rhel-subscription/        # rhc connect (vaulted key/org)
│   ├── sshd-hardening/           # key-only SSH
│   ├── firewalld/                # ports + peer-only rich rules
│   ├── selinux/                  # permissive bootstrap -> enforcing later
│   ├── nfs-client/               # mount NFS from pve (.35)
│   ├── k3s-server/               # K3s reference (pre-RKE2; retained for history)
│   ├── rke2-server/              # install/config RKE2 server (joining)
│   ├── metallb/                  # documents the ServiceLB replacement
│   ├── pbs-client/               # backup-agent client bits (optional)
│   └── drift-check/              # read-only checks for config drift
└── README.md
```

## Vault

`group_vars/rhel_vault.yml` is encrypted with Ansible Vault. The password is
**outside the repository** at `~/.config/ansible/vault-pass` (mode 600). Never
commit the password or plaintext credentials. The activation key was provided
in chat, so **rotate it after the initial VM registrations**.

Decrypt/view (does not print here):
```sh
nix shell nixpkgs#ansible -c ansible-vault view \
  --vault-password-file ~/.config/ansible/vault-pass \
  hosts/ansible/group_vars/rhel_vault.yml
```

## Usage (execute only after plan approval)

```sh
nix shell nixpkgs#ansible -c ansible-playbook \
  -i hosts/ansible/inventory.ini \
  --vault-password-file ~/.config/ansible/vault-pass \
  hosts/ansible/site.yml --check --diff      # validation mode
```

Roles are inert until a play targets a host. The golden RHEL VM is created
separately in PVE (C2 step 3) and registered with `rhc connect`.

RKE2 note: the platform needs MetalLB (Traefik `LoadBalancer`), the
`local-path` provisioner and metrics-server deployed explicitly, and the
Traefik ACME/CrowdSec HelmChartConfig re-applied to RKE2. Keep the old K3s
role as reference only — it is not in any play.

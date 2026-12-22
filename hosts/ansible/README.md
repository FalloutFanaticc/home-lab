# Ansible — RHEL guests + PVE-side provisioning

Git is the source of truth. Ansible owns OS-level configuration on the RHEL
guests and the PVE-side VM provisioning; Flux owns Kubernetes; GitHub Actions
validates syntax and inventory on every push/PR.

The full from-scratch rebuild procedure and the secrets inventory live in
[`docs/runbooks/rebuild-rke2-from-git.md`](../../docs/runbooks/rebuild-rke2-from-git.md);
the build history and cutover TODOs live in
[`docs/runbooks/rhel-node-migration-plan.md`](../../docs/runbooks/rhel-node-migration-plan.md).

## Layout

```
hosts/ansible/
├── ansible.cfg                     # pins inventory + roles; run from this directory
├── inventory.ini                   # pve_hosts, rke2_nodes (planned), rke2_test_nodes
├── requirements.yml                # collections: ansible.posix, community.general
├── site.yml                        # PVE drift reports + RHEL guest baseline
├── rebuild-rke2-cluster.yml        # full cluster lifecycle (provision→baseline→bootstrap→join)
├── group_vars/
│   ├── all.yml                     # non-secret defaults (versions, lab network)
│   ├── pve_hosts.yml               # golden template VMID, surgery mount point
│   ├── rke2_nodes.yml              # production cluster vars (placeholder VMIDs until cutover)
│   ├── rke2_test_nodes.yml         # test cluster vars (peers, TLS SANs, NM keyfile UUIDs)
│   └── rhel_vault.yml              # Ansible Vault (mode 0600): RH activation key + org ID
├── templates/
│   └── nmconnection.j2             # static NetworkManager keyfile (PVE-side disk surgery)
└── roles/
    ├── cockpit/                    # RHEL web console; 9090/tcp restricted to the management LAN
    #                               # LAN names (Pi-hole, out of band): cockpit1.home.lab → .80,
    #                               # cockpit2.home.lab → .81, cockpit3.home.lab → .82;
    #                               # cockpit.home.lab aliases .80. Open https://<name>:9090
    #                               # and accept Cockpit's per-host self-signed certificate.
    ├── common/                     # baseline packages, timezone, journald limits, qemu-guest-agent, sudo group
    ├── drift-check/                # read-only PVE drift reports (never modifies a host)
    ├── firewalld/                  # RKE2 node ports, peer-only etcd, pod/service trusted sources
    ├── metallb/                    # documents the MetalLB requirement (deployed via GitOps, not here)
    ├── network-static/             # static NetworkManager keyfile (replaces DHCP)
    ├── nfs-client/                 # NFS client mount of the pve media export
    ├── pbs-client/                 # intentional no-op placeholder (ownership map)
    ├── pve-rke2-vm/                # PVE-side: full clone of template 125, disk surgery, migrate, start
    ├── rhel-subscription/          # rhc connect with vaulted activation key (skips registered guests)
    ├── rke2-server/                # install + configure RKE2; bootstrap or join; publishes join-token fact
    ├── selinux/                    # full disable (required by RKE2; permissive is not enough)
    ├── sshd-hardening/             # key-only SSH drop-in (mirrors hosts/ssh/10-hardening.conf)
    └── template-fixups/            # repair golden-template 125 quirks (0-byte rhsm.conf/selinux config, ...)
```

## Inventory conventions

- **The first member of an `rke2*` group is the bootstrap (first) server** —
  `rebuild-rke2-cluster.yml` relies on this ordering.
- Inline host vars: `rke2_node_name` (Kubernetes/RKE2 node name, may differ
  from the inventory hostname), `rke2_vm_id` (PVE VMID), `rke2_vm_target`
  (PVE cluster node hostname the VM runs on — must be an exact `pvecm nodes` name).
- `rke2_nodes` is the **planned production** group (VMs not built yet; VMIDs
  129–131 and targets are placeholders pending the production build decision).
  `rke2_test_nodes` is the **live test cluster** (VMs 126/127/128, IPs
  .80/.81/.82). Production TLS SANs are already in the test cluster's certs,
  so the same manifests work at cutover.
- SSH keys are pinned per group; private keys live outside Git.

## Playbooks

Run everything from this directory (`ansible.cfg` pins inventory + roles).

```sh
# Dry run first — always (expect only genuinely-drifted tasks to report changed)
nix shell nixpkgs#ansible -c ansible-playbook rebuild-rke2-cluster.yml \
  --check --diff --vault-password-file ~/.config/ansible/vault-pass

# Apply (test cluster; the default cluster_group is rke2_test_nodes)
nix shell nixpkgs#ansible -c ansible-playbook rebuild-rke2-cluster.yml \
  --vault-password-file ~/.config/ansible/vault-pass

# Production (after filling in the real VMIDs/targets in inventory.ini)
nix shell nixpkgs#ansible -c ansible-playbook rebuild-rke2-cluster.yml \
  -e cluster_group=rke2_nodes --vault-password-file ~/.config/ansible/vault-pass
```

`site.yml` covers the guest baseline only (plus read-only PVE drift reports);
the full cluster lifecycle is `rebuild-rke2-cluster.yml`. Tags are ordered
`provision` → `baseline` → `rke2` for partial runs. Play order in the rebuild
playbook is load-bearing: provision (PVE clones + surgery) → baseline
(identity/network/SELinux/firewall/subscription) → bootstrap (first server
alone, generates CA + canonical token) → join (remaining servers one at a
time, `serial: 1`, each gated on node Ready).

## Secrets handling

- `group_vars/rhel_vault.yml` (Ansible Vault, mode 0600) holds the Red Hat
  activation key + org ID. It is loaded via play-level `vars_files` in both
  baseline plays — **not** via group_vars auto-loading, because no inventory
  group is named after the file. Keep that wiring if you move anything.
- The vault password lives at `~/.config/ansible/vault-pass` on the
  workstation (outside Git and the Nix store). CI reads the same value from
  the repository secret `ANSIBLE_VAULT_PASSWORD` — `--syntax-check` decrypts
  play-level `vars_files` at parse time, so CI cannot syntax-check vault-free.
- The RKE2 join token is **never stored in Git**: the `rke2-server` role
  slurps the canonical token from the first server's
  `/var/lib/rancher/rke2/server/token` into a runtime fact at bootstrap time.

## CI gate

The `ansible` job in `.github/workflows/validate.yml` installs the collections
from `requirements.yml`, syntax-checks both playbooks, and renders
`ansible-inventory --graph`. **ansible-lint is intentionally not enforced**:
its default profile flags the deliberate hyphenated role names, handler name
casing, and `no-changed-when` on idempotent command tasks; syntax-check plus
inventory validation are the reliable regression gate.

## Validation status

2026-12-20: a full `--check --diff` dry run against the live test cluster
caught five real bugs (node-local `qm status` re-clone, rhel-subscription
check-mode guards, task-level `vars:` placement, never-true template-fixups
guards, invalid `persistent` param on `ansible.posix.selinux`). All fixed;
apply-mode converged the cluster (one clean rke2 restart on 126); a final
full `--check` shows `changed=0` on all plays — the repo reproduces the live
state byte-for-byte. A latent secret-loading bug (`rhel_vault.yml` never
loaded by any group or `vars_files`) was found during documentation work and
fixed the same way; verify any future change to the baseline plays with
`--check` **and** a fresh-registration dry run.

Cockpit login: the role creates a local account (`cockpit_admin_user`, default
`cockpit`) with membership in `wheel`, and fills `/etc/sudoers.d/wheel` so the
"Reuse my password for privileged tasks" option works. The account password is
vaulted in `group_vars/rhel_vault.yml` (`cockpit_admin_password`); it is never
stored in Git in plaintext. Log in at `https://<node>:9090` with the vaulted
credentials (Cockpit uses system/PAM users, not a built-in admin/admin).

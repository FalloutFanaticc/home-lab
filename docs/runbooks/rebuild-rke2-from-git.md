# Rebuild the RKE2 cluster from Git

Rebuild the 3-node RKE2 HA cluster end-to-end from this repository plus the
secrets inventoried below — no tribal knowledge, no staged tokens. The
automation lives in [`hosts/ansible/`](../../hosts/ansible/) (see its README
for layout and conventions); build history, live-build gotchas, and cutover
TODOs live in the [RHEL node migration plan](rhel-node-migration-plan.md).

Companion runbooks: [dr-rebuild](dr-rebuild.md) (cluster DR),
[flux-bootstrap-recovery](flux-bootstrap-recovery.md) (Flux itself),
[pbs-recovery](pbs-recovery.md) (VM/CT backups). Companion scripts:
`scripts/verify-cluster.sh`, `scripts/bootstrap-flux.sh`,
`scripts/restore-restic.sh`.

## Prerequisites

- PVE cluster reachable; **golden template 125 `rhel9-golden`** on pve
  (RHEL 9.9, registered, root SSH key `k3s_ed25519`, qemu-guest-agent/chronyd
  enabled). RHEL 9.9 DVD ISO staged at pve
  `/var/lib/vz/template/iso/rhel-9.9-x86_64-dvd.iso` (template rebuilds only).
- NFS export `/mnt/media/kubernetes` on pve (`.35`) — PVC data path post-rebuild.
- Workstation: `nix`, the SSH private keys below, the vault password file,
  the repo checked out. All Ansible commands run from `hosts/ansible/`.

## Secrets inventory (paths only — values never appear in Git)

| Secret | Where it lives | Notes |
|---|---|---|
| Ansible Vault password | `~/.config/ansible/vault-pass` (workstation) | Outside Git and the Nix store. Also stored as the GitHub repo secret `ANSIBLE_VAULT_PASSWORD` so CI can syntax-check (parse-time `vars_files` decryption). |
| Red Hat activation key + org ID | `hosts/ansible/group_vars/rhel_vault.yml` (Ansible Vault, mode 0600) | Org ID `20934674` (not secret, recorded in the migration plan); the key is. Loaded via play-level `vars_files` in both baseline plays. Rotate at cutover (migration TODO). |
| RKE2 join token | Generated at runtime; canonical copy at `/var/lib/rancher/rke2/server/token` on the first server | **Never committed.** Slurped into a fact by the `rke2-server` role at bootstrap. Rotation below. |
| SSH private keys | `~/.ssh/homelab_proxmox_ed25519` (PVE hosts), `~/.ssh/k3s_ed25519` (RHEL guests) | Public halves: PVE `authorized_keys`; template 125 root `authorized_keys`. |
| SOPS age private key | `~/.config/sops/age/keys.txt` (workstation) + offline backup | Needed **after** the rebuild for Flux to decrypt in-Git Secrets (`sops-age` Secret in `flux-system`, key name must be `age.agekey`). Not needed for the RKE2 rebuild itself. |
| Restic repo password | `/root/.config/restic/media-repo-password` on pve + offline copy in the owner's password manager | Without it the PVC-data repo is unrecoverable. |
| Hugging Face token | Out-of-band (owner's password manager) | No HF-named Secret exists in Git or on the current cluster (checked 2026-12-21, incl. the SOPS-encrypted llmcord secret). Recreate out-of-band if llmcord needs it post-rebuild; rotate at cutover (migration TODO). |
| `duckdns-token` (kube-system) | Out-of-band | Traefik ACME renewals; recreate per [dr-rebuild](dr-rebuild.md). |

App-level Secrets that are **SOPS-encrypted in Git** (grafana-admin,
alertmanager-telegram, pve-exporter-credentials, authentik, vaultwarden,
llmcord) need no manual step: Flux restores them once the age key is in place.

## Join token: handling and rotation

- **How it works:** the bootstrap server generates the CA and the canonical
  token at `/var/lib/rancher/rke2/server/token`. The `rke2-server` role slurps
  it into a runtime fact (`rke2_join_token`, `no_log`) and renders it into
  joining servers' `config.yaml`. Nothing is staged, nothing is committed.
- **K10 trap:** the 64 hex digits after the `K10` prefix are the SHA256 of
  the CA bundle served at `:9345/cacerts`. Never hand-write a token into a
  first server's config; always verify
  `curl -sk https://<first-server>:9345/cacerts | sha256sum` equals the
  token's K10 portion (migration plan, "Gotchas from the live build").
- **Rotation (e.g. token was exposed):** on the first server — stop
  `rke2-server`, remove `/var/lib/rancher/rke2/server/token`, start the
  service; a fresh canonical token is regenerated on boot (verify: the file
  exists again and the K10/cacerts hash matches above). Existing members are
  unaffected (the CA does not change); the new token is used for any future
  joins, and a rebuild run re-slurps it automatically. Do not edit tokens
  into config files by hand.

## Rebuild procedure

0. **Dry run first** (expect `changed` only on tasks that genuinely differ):

   ```sh
   cd hosts/ansible
   nix shell nixpkgs#ansible -c ansible-playbook rebuild-rke2-cluster.yml \
     --check --diff --vault-password-file ~/.config/ansible/vault-pass
   ```

1. **Apply** (test cluster; production adds `-e cluster_group=rke2_nodes`
   after filling in the real VMIDs/targets in `inventory.ini`):

   ```sh
   nix shell nixpkgs#ansible -c ansible-playbook rebuild-rke2-cluster.yml \
     --vault-password-file ~/.config/ansible/vault-pass
   ```

   Play order is load-bearing: **provision** (PVE full-clones template 125,
   host-side disk surgery on the stopped clone — unique machine-id, hostname,
   static NM keyfile — then offline-migrates to the target node and starts) →
   **baseline** (template fixups, static network, SELinux full-disable,
   firewalld, Red Hat subscription, journald/sshd) → **bootstrap** (first
   group member alone; generates CA + token) → **join** (remaining servers
   one at a time, `serial: 1`, each gated on node Ready via delegated
   `kubectl wait`).

2. **Validation gates** (all must pass before calling the rebuild done):

   - `kubectl get nodes` (use `/var/lib/rancher/rke2/bin/kubectl
     --kubeconfig /etc/rancher/rke2/rke2.yaml` on a server) shows 3× Ready.
   - etcd 3/3: `kubectl -n kube-system get pods -l component=etcd`.
   - First server's `/etc/rancher/rke2/config.yaml`: mode `0600`, **no
     token line**; joiners have `token:` + `server: https://<first>:9345`.
   - Re-run step 0 → **`changed=0` on all plays** (zero drift).

3. **Post-rebuild (cluster level, not OS level):**

   - Flux: `scripts/bootstrap-flux.sh --age-key <offline age key file>`
     (installs `sops-age`; see [flux-bootstrap-recovery](flux-bootstrap-recovery.md)).
   - Out-of-band Secrets: `duckdns-token` in kube-system; HF token for llmcord.
   - PVC data: `scripts/restore-restic.sh latest /restore-target` on the host
     holding the repo; local-path PV trees from
     `/mnt/media/migration-staging/` (see migration plan C3/C5).
   - `scripts/verify-cluster.sh`; then the cutover checklist in the
     [migration plan](rhel-node-migration-plan.md) ("Cutover TODO").

## Validation record: fresh rebuild test (2026-12-20/21)

Executed as a full from-scratch test: the RKE2 **test** VMs (126/127/128)
were destroyed and rebuilt from this repository + vaulted secrets alone.
Production placeholders (129-131) and the rollback K3s VMs (121/123/124)
were not touched.

- **Clean rebuild time: 26m59s** wall clock (one uninterrupted apply of
  `rebuild-rke2-cluster.yml` with the fixes below in place). It covers 3
  full clones with host-side surgery, 2 offline migrations, 3 baselines,
  bootstrap and 2 serial joins.
- **Post-rebuild `--check`: `changed=0`** on all four plays (~48s warm,
  fact cache enabled).
- Gates verified: 3× nodes Ready; etcd 3/3 Running; `/etc/rancher/rke2/
  config.yaml` mode 0600 with **no token line on the first server** and
  `token:` + `server:` on joiners; SELinux Disabled; `Overall Status:
  Registered` on all three; static IPs .80/.81/.82; K10 token hash equals
  `sha256(curl -sk https://<first>:9345/cacerts)`; no join token and no
  activation key present in the captured play logs.

Two apply-only bugs were found and fixed during the test (`--check` cannot
catch them: command tasks are skipped in check mode):

1. The disk-volume regex matched the template's empty cdrom
   (`ide2: none,media=cdrom`) before `scsi0`, so `pvesm path none` failed.
   Fixed by matching only `scsi`/`virtio` disks.
2. After offline migration, `qm start` still ran on `pve` (where the play
   runs) instead of the VM's new node: `Configuration file
   nodes/pve/qemu-server/<id>.conf does not exist`. Fixed with the
   `pve_node_hosts` mapping in `group_vars/pve_hosts.yml` and
   `delegate_to` on the start task.

Operational notes from the test:

- After destroying/recreating VMs, clear the fact cache before the apply:
  `rm -rf /tmp/ansible-facts`. With `gathering = smart` (ansible.cfg),
  stale facts for the recreated guests would be reused for up to an hour.
- A `--check` dry run is only meaningful **before** teardown. Once the VMs
  are gone, check mode skips the provisioning commands and cannot validate
  a rebuild; the apply itself is the test.
- VM 998 (`fresh-control-test`, stopped on pve) was left untouched; it is
  not part of the inventory.

## Failure modes and rollback

- **Existing VMIDs are converged, not rebuilt.** The provision play skips a
  VMID that already exists cluster-wide (probe: `pvesh get /cluster/resources`,
  not node-local `qm status`). Delete a VM to force a fresh clone.
- **Surgery failure midway:** the loop device may still be attached on pve —
  `losetup -D` + umount `/mnt/rke2-vm-surgery`, fix, re-run. The play is
  idempotent.
- **Linked-clone trap:** always `qm clone 125 <vmid> --full 1`; linked clones
  pin the origin volume to pve and block migration (the role does this for
  you — never clone by hand).
- **SELinux must be fully disabled** before RKE2 (permissive is not enough:
  runc fails with `write /1/attr/keycreate`); the `selinux` role handles
  grubby + `/etc/selinux/config` + reboot.
- **Firewall:** pods need 6443/9345/10250/9099/tcp + 8472/udp and peer-only
  2379–2380/8080 among the servers, or every add-on fails with
  `dial tcp 10.43.0.1:443: i/o timeout` (the `firewalld` role codifies this).
- **Pods cannot reach each other or cluster DNS while pod→API works:**
  firewalld's forward chain rejects CNI traffic because the cali*/flannel
  interfaces belong to no zone. The `firewalld` role puts the pod and
  service CIDRs into the trusted zone (target ACCEPT); without it even
  same-node pod-to-pod traffic fails (found and fixed 2026-12-21).
- **Rollback:** the playbook is convergent — re-running is always safe. The
  retired NixOS K3s VMs (121/123/124) stay stopped as the fallback
  (`qm start`) until cutover validation completes; nothing about a failed
  RKE2 rebuild touches them.

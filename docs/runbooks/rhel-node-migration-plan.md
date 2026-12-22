# Phase 4 — RHEL node migration plan

> **2026-12-22 update — app-data migration complete.** The RKE2 cluster is now
> being treated as the new (production) cluster, not a test sandbox. All app
> data from the staged K3s local-path backup
> (`/mnt/media/migration-staging/worker/local-path-worker.tar`, 2.8 GB) has
> been restored into the new PVCs. Procedure and validation gates:
> [App data migration](app-data-migration.md). The router WAN 80/443 forwards
> and DuckDNS A record were repointed to the new cluster (see
> [public edge](public-edge.md)). Cutover of the remaining cluster-level
> items (CrowdSec/authentik, network policies) is still pending.

**Status: IN PROGRESS — parallel RKE2 test cluster live.** Stages C1–C3 executed 2026-12-19; a full 3-node RKE2 HA cluster was then built alongside (not in place of) the K3s VMs on 2026-12-19/20 and is operational (see "Current status" below). Cutover (C4–C6) has not happened: the K3s VMs 121/123/124 are shut down (rollback: `qm start`), and the RHEL test VMs 126/127/128 carry test IPs (.80/.81/.82), not the production IPs (.66/.67/.68). Every change remains reversible; each step has a validation gate. The entire guest/cluster build is now codified in Ansible (`hosts/ansible/`) and validated to zero drift — see [Rebuild RKE2 from Git](rebuild-rke2-from-git.md).

## Decisions recorded (2026-12-19)

| Decision | Outcome |
|---|---|
| Virtualization layer | **Keep Proxmox VE**; do not replace with RHEL/KVM. |
| Guest OS | Convert the three NixOS K3s VMs (**121 control, 123 worker, 124 server3**) to **RHEL 9.9 + RKE2 v1.35.12+rke2r1**, one node at a time, slowly. No rushed cutover. Boot ISO is staged on pve; register in the installer with the activation key (Vaulted). |
| Container platform | K3s → **RKE2** folded into the node rebuild (2026-12-19). Same Kubernetes 1.35 minor, but Traefik becomes RKE2-managed, ServiceLB is replaced by **MetalLB**, CNI changes to **canal**, and `local-path`/metrics-server must be deployed explicitly. |
| Backup copy | **No off-host copy.** Keep all staging on the one 2.7T media disk (same-disk risk explicitly accepted). |
| Legacy CTs | **Retire duplicates after verification** (CT 109 Authentik, CT 117 Vaultwarden, CT 107 NPMplus); stop + back up appdata, do not delete data. |
| Advanced tools | **Defer AWX, HashiCorp Vault, NetBox, and a second test cluster.** |
| Advanced networking | VLANs/VRFs deferred until a managed switch exists (no hardware evidence today). |

## Preconditions and staged artifacts (verified)

- PBS datastore copy: `/mnt/media/pbs-backup/datastore.tar` (118G, 134,240 entries, zero errors, 67,646 chunk files + 65,537 dirs matching source, 1 GB read-back OK) plus `pbs-config.tar` and `snapshot-manifest.txt`.
- Restic: `/mnt/media/restic-k8s` (3.1G, snapshot `ad3fa092`, `restic check` clean), password at `/root/.config/restic/media-repo-password` on pve, timer active with media excluded.
- Worker local-path PVs: `local-path-worker-pvcs.tar` inside the Restic snapshot (12 dirs incl. Vaultwarden DB, Authentik Postgres, app configs).
- RKE2 identity material (source, before conversion): server token `/var/lib/rancher/k3s/server/token`, secrets-encryption `encryption-config.json` + `encryption-state.json` in `/var/lib/rancher/k3s/server/cred/`, 12h etcd snapshots (5 retained). These are staged into `/mnt/media/migration-staging/` at C3 and re-seeded to RKE2's `/var/lib/rancher/rke2/server/...` paths.
- SOPS age private key at `~/.config/sops/age/keys.txt` on the workstation; `sops-age` Secret in `flux-system` (key name `age.agekey`).
- SSH: root keys to all three PVE hosts (`homelab_proxmox_ed25519`); user/password to K3s nodes; `gh` authenticated for GitOps pushes.
- **RHEL subscription:** provisioned (Developer subscription, org `20934674`). The activation key and org ID are in Ansible Vault (`hosts/ansible/group_vars/rhel_vault.yml`), password outside Git and outside the Nix store. No RHEL credential appears in this document or the public repo.
- **RHEL 9.9 golden template:** PVE template VM **125 `rhel9-golden`** on pve (local-lvm, 2 cores/4 GiB, 40 GiB virtio-scsi-single, installed from `rhel-9.9-x86_64-dvd.iso`). Verified 2026-12-19: RHEL 9.9 (Plow), hostname `golden-template`, registered + baseos/appstream repos, root SSH key `k3s_ed25519`, SELinux permissive bootstrap, qemu-guest-agent/chronyd/sshd enabled. Clone per guest; do not boot directly. **Template quirks (found 2026-12-20 building VMs 127/128):** (a) `qm clone` defaults to a **linked** clone whose origin volume pins the VM to the source host — always use `qm clone 125 <vmid> --full 1` for VMs that may migrate; (b) clones duplicate the template's `/etc/machine-id`, `/etc/hostname`, and Red Hat subscription identity (`golden-template` consumer) — do host-side disk surgery (unique machine-id + hostname) before first boot, and re-register per-node subscriptions at cutover; (c) `/etc/rhsm/rhsm.conf` and `/etc/selinux/config` are 0-byte in the template (dnf still worked via a static `redhat.repo`; minimal configs restored on the clones); (d) the XFS log is dirty ("failed to locate log tail") — clones self-recover on first guest boot; (e) the root password is locked and there is no serial-getty link, so the serial console shows only the kernel log — plan on SSH + static IP; (f) `qm guest exec` is disabled by policy (guest-agent read-only commands still work).
- RHEL 9.9 DVD ISO staged at pve `/var/lib/vz/template/iso/rhel-9.9-x86_64-dvd.iso` (install without CDN; registration in `%post` or Ansible).

## Migration sequence and hold points

```
H0  software-only hardening + config snapshots (no OS changes)
 ↓
H1  Ansible foundation + RHEL 9 golden VM template (built, not deployed)
 ↓
H2  convert server3 (VM 124)  → validate → HOLD
 ↓
H3  convert worker (VM 123)   → validate → HOLD
 ↓
H4  convert control (VM 121)  → validate → HOLD
 ↓
H5  retire duplicate CTs after verification, update docs, final validation
```

At least two RKE2 servers stay up at all times; etcd quorum (2/3) is never lost.

## Current status (2026-12-20)

**A 3-node HA RKE2 test cluster is live**, built alongside (not in place of) the K3s VMs per the C3 correction below. C1–C3 are done; the parallel-cluster build supersedes the C4–C6 in-place conversion plan, which is retained as a fallback reference. Cutover has **not** happened yet.

| VM | PVE host | Guest hostname | RKE2 node | Test IP | Planned final IP |
|---|---|---|---|---|---|
| 126 `rke2-c1` | pve | control | control | 192.168.0.80 | 192.168.0.66 |
| 127 | proxmoxgrayson | worker | worker | 192.168.0.81 | 192.168.0.67 |
| 128 | steamdeck | server3 | server3 | 192.168.0.82 | 192.168.0.68 |

- All three nodes are `control-plane,etcd` and **Ready**; RKE2 v1.35.12+rke2r1 on RHEL 9.9.
- etcd 3-member quorum verified with a configmap write/read/delete round-trip (no standalone etcdctl on 126).
- TLS SANs already include both the test IPs (.80/.81/.82) and the final production IPs (.66/.67/.68).
- secrets-encryption is enabled cluster-wide; v1.35 auto-manages the key, so joining servers only need `secrets-encryption: true` (no manual encryption-config seeding).
- Workload state: 50 Running / 14 Pending / 0 CrashLoop; Flux controllers Running and reconciling (the test overlay keeps apps suspended). The 14 Pends are deliberate cutover gaps: the NFS CSI driver is not installed, production node-affinity labels are absent, and local-path PVCs are WaitForFirstConsumer.
- NixOS K3s VMs 121/123/124 are **gracefully shut down** (user-authorized, to free RAM during the build). Rollback = `qm start` on each. Keep ≥7 days after cutover.

### Codification (2026-12-20/21)

The full build is now codified in Ansible (`hosts/ansible/`): the inventory
and 13 roles reproduce everything from golden template 125 to a zero-drift
RKE2 cluster, and `rebuild-rke2-cluster.yml` orchestrates the whole lifecycle
(provision → baseline → bootstrap → serial join). Validation chain:

- A full `--check --diff` dry run against the live cluster caught and fixed
  five real bugs (node-local `qm status` re-clone, rhel-subscription
  check-mode guards, task-level `vars:` placement, never-true
  template-fixups guards, invalid `persistent` param on
  `ansible.posix.selinux`).
- Apply-mode convergence: baseline (journald/sshd + 126's NM keyfile
  DHCP→static; the running connection is preserved — same IP, no flap) and
  rke2 (126's config.yaml: mode 600, token line removed, `.81/.82` SANs
  added; one clean restart). No cluster regression: nodes Ready, etcd 3/3.
- The final full `--check` shows `changed=0` on all four plays — the repo
  reproduces the live state byte-for-byte.
- A latent secret-loading bug was found and fixed while documenting:
  `group_vars/rhel_vault.yml` was referenced by no group and no `vars_files`
  (check-mode passed only because registration is skipped on registered
  nodes; a fresh rebuild would have failed). It is now loaded via
  play-level `vars_files` in both baseline plays.
- CI gate added (`.github/workflows/validate.yml`, job `ansible`):
  collection install + syntax-check of both playbooks +
  `ansible-inventory --graph`. ansible-lint is intentionally not enforced
  (see `hosts/ansible/README.md`).
- Secrets inventory + from-scratch procedure:
  [rebuild-rke2-from-git.md](rebuild-rke2-from-git.md).

### Build log (VMs 127/128, 2026-12-19/20)

Same procedure per node, joining one server at a time for etcd safety:
1. `qm clone 125 <vmid> --full 1` on pve.
2. Host-side disk surgery before first boot: unique `/etc/machine-id`, set `/etc/hostname`.
3. Migrate the VM to its target PVE host (only possible with full clones).
4. Pre-write a static NetworkManager keyfile (.81/.82: gw .1, dns .42 + 1.1.1.1, interface-name match, no MAC pin) and `/etc/rancher/rke2/config.yaml` (canonical token from 126, `server: https://192.168.0.80:9345`, node name/IP, tls-san for .80/.81/.82/.66/.67/.68, `write-kubeconfig-mode: 0644`, `secrets-encryption: true`, traefik ingress).
5. Disable SELinux fully (`grubby --args=selinux=0` + `SELINUX=disabled` + reboot) before RKE2.
6. firewalld: 6443/9345/10250/9099/tcp + 8472/udp + peer-only 2379-2380/tcp rich rules among .80/.81/.82 (126 also received the etcd peering rules it lacked while solo).
7. Install via the official script pinned to `INSTALL_RKE2_VERSION=v1.35.12+rke2r1 INSTALL_RKE2_TYPE=server` (rpm method chosen automatically when dnf works).
8. `systemctl enable --now rke2-server`; wait for Ready before joining the next node.

### Gotchas from the live build

- **K10 join-token trap:** the 64 hex digits after the `K10` prefix are the SHA256 of the CA bundle served at `:9345/cacerts`, which the first server cannot know before it generates its own CA — so a hand-written K10 token in the first server's config.yaml never validates for joiners (`CA cert validation failed ... x509: certificate signed by unknown authority`). Always join with the canonical `/var/lib/rancher/rke2/server/token` and verify that `curl -sk https://<server>:9345/cacerts | sha256sum` equals the token's K10 portion. The token is a secret — reference it by path, never commit it; it was displayed in chat during the build, so rotate post-cutover.
- **Stale pod-IP failure mode:** pods that survived a node-pool change can hold IPs whose host-side CNI state is gone — only those pods get API timeouts (`dial tcp 10.43.0.1:443: i/o timeout`) while fresh pods on every node work. Fix = delete the pods (fresh IPs); no config change. This recovered 4 Flux controllers + kube-state-metrics after ~8h of crashlooping.
- **Template 125 quirks:** see the golden-template bullet above (0-byte rhsm.conf/selinux config, dirty XFS log, linked-clone default, shared subscription identity, locked root password + kernel-log-only serial console, `qm guest exec` disabled).

### Cutover TODO (not started)

- [ ] Install the NFS CSI driver (unblocks 9 unbound PVCs).
- [ ] Unsuspend the MetalLB HelmRelease and apply `infrastructure/loadbalancer/cutover/`.
- [ ] Decide the production node build: rebuild 121/123/124 in place vs. new VMs re-IP'd to .66/.67/.68 (the Ansible codification is done — see "Codification" above; production group_vars exist with placeholder VMIDs 129–131).
- [ ] Restore local-path PV data from the `/mnt/media/migration-staging/worker/` tars.
- [ ] Apply production node-affinity labels (pve-exporter, security-audit, vaultwarden).
- [ ] Rotate the RKE2 join token (displayed in chat during the build).
- [ ] Rotate the Hugging Face token and the Red Hat activation key (`hosts/ansible/group_vars/rhel_vault.yml`).
- [ ] Re-register each node with a unique subscription identity (clones currently share `golden-template`).
- [ ] After ≥7 days stable, retire NixOS VMs 121/123/124.

---

## C1 — Software-only hardening and config snapshots (H0)

**Objective:** remove low-risk drift and close edge gaps before touching OSes.
**Dependencies:** none. **Resources:** none. **Security:** improves edge posture; changes are reversible via Git/Flux.
**Procedure (intended, not executed):**
1. Add `security-headers` and `crowdsec-bouncer` Middlewares to every public/hosted IngressRoute that lacks them (namespace-local copies required — Traefik cross-namespace is disabled).
2. Replace the placeholder ACME contact `traefik@fanaticc.duckdns.org` with a monitored inbox.
3. Snapshot PVE/PBS config into Git (`hosts/inventory/<host>/`): `pveum user/acl list`, `jobs.cfg`, `/etc/pve/firewall/*`, VM/CT configs (redact MACs? keep — RFC1918/VM MACs are already in repo), `sshd -T`, authorized_keys **comments/fingerprints only**.
4. Correct stale docs found in reconnaissance: `backup/README.md`, `docs/runbooks/pbs-recovery.md`, `docs/audits/networkpolicy-audit.md`, `docs/audits/storage-remediation.md`.
**Validation:** `kubectl kustomize` + `kubeconform` pass; Flux Kustomizations True; public routes return expected 200/302; GitHub Actions green.
**Rollback:** revert the commit; Flux reconciles previous manifests; docs edits are text-only.
**Impact:** none to workloads; brief route middleware reload.

## C2 — Ansible foundation and RHEL 9 golden template (H1)

**Objective:** make host configuration reproducible before converting any node.
**Dependencies:** RHEL subscription (activation key/org in Ansible Vault). **Resources:** one stopped test VM or the existing stopped VM 998 on pve is reusable for template work; no purchases.
**Security:** key-only SSH, no plaintext credentials in Git; Vault password stored outside the repo.
**Procedure:**
1. Create `hosts/ansible/` with inventory for the three PVE hosts and the future RHEL guests; group by role (`pve_hosts`, `rke2_nodes`, `infra_guests`).
2. Roles: `common` (users, sudo, packages, timezone, journald limits), `rhel-subscription` (register via Vaulted activation key), `sshd-hardening`, `firewalld` (port set and peer-only rich rules), `selinux` (initial permissive), `nfs-client`, `rke2-server`, `metallb`, `pbs-client`, `drift-check` (Ansible `--check`).
3. Build a minimal RHEL 9.9 VM template in PVE (stopped, not attached to the cluster): kickstart/cloud-init, Ansible-hardened, qemu-guest-agent, `container-selinux`, NFS tools, i915 firmware (for worker), no desktop. Use a distinct VMID and static IP for the template — do not reuse node IPs.
4. **RKE2 platform add-ons are prepared and gated** in Git: `infrastructure/loadbalancer` (MetalLB, HelmRelease suspended until cutover), `infrastructure/storage/local-path`, `infrastructure/controllers` (metrics-server), and `infrastructure/traefik/helmchartconfig-rke2.yaml`. At cutover, unsuspend the HelmReleases and apply `loadbalancer/cutover/`. Keep current K3s manifests until a node is actually converted.
4. Document golden-image rebuild and config drift procedures.
**Validation:** Ansible syntax/check mode clean; template boots, registers subscription, `sshd -T` matches hardened policy; `firewall-cmd --list-all` reviewed; no secrets in Git (`git grep` for token/password patterns).
**Rollback:** delete the stopped template VM; Ansible files are inert until applied.
**Impact:** none on production.

## C3 — Pre-conversion staging and safety check

**STATUS: EXECUTED 2026-12-19.** Staged on pve at `/mnt/media/migration-staging/worker/`:
`c3-files.tar` (token 109B, encryption config/state, admin kubeconfig, config drop-ins, cluster state dumps),
`etcd-c3-pre-conversion.tar` (12.7MB snapshot `c3-pre-conversion-worker-1797725345`),
`local-path-worker.tar` (2.7G, 12 PV dirs, 23,165 entries), and `SHA256SUMS`.
A fresh Restic snapshot `d426269f` was taken first. Validation: checksums recorded, token and a sample
Sonarr `config.xml` restored from the archives. etcd member list could not be recorded (no `etcdctl` binary);
`k3s etcd-snapshot ls` confirms the snapshot.

> **CORRECTION (found during C3): RKE2 cannot join a K3s embedded-etcd cluster.** The RKE2 join path uses its
> own supervisor (:9345) and etcd membership bootstrap; a K3s server does not serve it. So C4–C6 are **not**
> an in-place node-by-node membership swap. The realistic path is a **parallel RKE2 cluster** built on new
> RHEL VMs, workloads re-applied by Flux from Git, PV data restored from the staged tars, then a cutover of
> DNS/edge before decommissioning the K3s VMs. Rollback = keep the old cluster running until validated.
> The staged secrets-encryption keys remain useful only if old etcd data ever needs restoring.

> **RKE2 live-build findings (2026-12-19, VM 126 `rke2-c1`, RKE2 v1.35.12+rke2r1 on RHEL 9.9):**
> 1. SELinux must be **fully disabled** (`selinux=0` + `SELINUX=disabled`) for the bootstrap; *permissive* is
>    not enough — runc fails with `write /1/attr/keycreate: invalid argument`. Re-enabling is a later phase
>    with `rke2-selinux`.
> 2. firewalld must allow 6443/9345/10250/8472-udp/9099 (and 2379-2380/8080 peer-only), otherwise pods
>    cannot reach the API service IP and every add-on/controller fails with `dial tcp 10.43.0.1:443: i/o timeout`.
> 3. The RKE2 token must be the full `K10<64-hex>::server:<64-hex>` format.
> 4. `/etc/rhsm/rhsm.conf` can end up empty after cloning/cleaning; restore it or dnf cannot fetch metadata.
> 5. Flux controllers on a single 2-core node can be killed by their own probes before startup; RKE2 also
>    bundles Traefik, metrics-server and the snapshot controller, so several add-ons planned as HelmReleases
>    may not be needed at cutover.
> 6. **A single 4 GiB / 2-core node cannot host the full stack** (clone test: 15 Running, 24 Pending, mostly
>    `Insufficient cpu`; NFS-backed PVCs unbound without the NFS CSI driver). The remaining two RKE2 VMs are
>    required before cutover.

**Objective:** make each node conversion individually reversible.
**Dependencies:** C1/C2 done; staged backups verified. **Resources:** a few GB on the media disk.
**Security:** all copies stay on the one disk (accepted); encryption keys handled root-only, never printed in chat/Git.
**Procedure:**
1. Re-verify `restic check` and the PBS tar listing; take a fresh Restic snapshot immediately before conversion begins.
2. Copy node-critical files to `/mnt/media/migration-staging/` per node: the server token, secrets-encryption config/state, and any config drop-ins, plus `rke2 etcd-snapshot save` output and worker's full local-path storage (12 PV dirs) as a root-owned tar. Re-seed them into RKE2's `/var/lib/rancher/rke2/server/` paths on the new VMs.
3. Record current node labels/taints, `kubectl get nodes -o wide`, etcd member list and IDs, HelmRelease/Kustomization status.
**Validation:** checksums recorded; restore test of one small file from each tar; etcd snapshot parseable (`rke2 etcd-snapshot ls`).
**Rollback:** nothing changed on nodes; staging only.
**Impact:** none.

## C4 — Convert server3 (VM 124) from NixOS to RHEL 9

**Objective:** lowest-risk first node; no local-path PVs, no GPU, 4 GiB.
**Dependencies:** C3 staging; kubelet/etcd API reachable on .66/.67. **Resources:** new RHEL VM on steamdeck with 2×2 cores, 4096 MiB, 32G disk, static `192.168.0.68`, hostname `server3`, q35/OVMF (pre-enrolled keys 0 only if unsigned ISO), same `ens18` interface name where practical.
**Security:** firewalld allows 6443/10250/9100/8472 and peer-only 2379/2380/8080 from .66/.67; SSH from management/peers; SELinux permissive initially; `container-selinux` installed.
**Procedure:**
1. Cordon/drain `server3`; delete the Node object; remove its etcd member (etcdctl with RKE2 certs) so no stale member remains.
2. Power off and keep the old NixOS VM **stopped, not deleted**.
3. Clone the RHEL golden template; set hostname/IP; sync time (chrony); verify DNS resolves `home.lab` via .42; apply Ansible `common`/`rhel-subscription`/`firewalld`/`selinux`/`rke2-server`.
4. Install **RKE2 v1.35.12+rke2r1** as a **joining server** using the staged token and `serverAddr: https://192.168.0.66:6443` in `/etc/rancher/rke2/config.yaml.d/`; node name `server3`, nodeIP `.68`; apply the TLS SAN and secrets-encryption drop-ins. Ensure MetalLB advertises the Traefik `LoadBalancer` on `.66` after the cluster is whole.
5. Wait for Ready; confirm it rejoins etcd as a voting member.
**Validation:** `kubectl get nodes` shows 3 Ready; etcd member count 3; `rke2 secrets-encrypt status` hashes match; Flux Kustomizations True; node-exporter/cAdvisor targets up for .68; draw.io/Grafana reachable.
**Rollback:** stop the new VM, power the old NixOS VM back on, rejoin with the same token, remove the new etcd member. Old VM retained ≥7 days.
**Impact:** brief pod reschedules; no stateful data on this node.

## C5 — Convert worker (VM 123) from NixOS to RHEL 9

**Objective:** move the node that owns all 12 local-path PVs and the iGPU passthrough.
**Dependencies:** C4 complete and stable ≥24h. **Resources:** new RHEL VM on pve, 2×2 cores, 8080 MiB, 44G disk, static `192.168.0.67`, hostname `worker`; **GPU passthrough** `hostpci0: 0000:00:02.0` from pve; `linux-firmware` for i915 VAAPI.
**Security:** same firewall/SELinux plan as C4; preserve the `all-squash` NFS mount to .35 (only the Kubernetes subtree).
**Procedure:**
1. Scale stateful Deployments using local-path to 0 replicas (Jellyfin, arr, Seerr, Tdarr, Vaultwarden, Authentik server/worker + Postgres, CrowdSec, etc.) via Git/Flux so databases are quiescent; confirm no writers.
2. Drain/cordon `worker`; delete Node; remove etcd member; power off old VM (keep it).
3. Copy `local-path-worker-pvcs.tar` staged in C3 onto the new VM's local-path storage directory preserving ownership/modes.
4. Build RHEL VM from template with GPU passthrough;/systemd NFS mount; apply Ansible roles; install RKE2 as joining server with hostname `worker`, nodeIP `.67`, token from staging; re-apply drop-ins and redeploy `local-path`.
5. Scale workloads back up via Git; confirm they schedule on `worker` (nodeSelector `kubernetes.io/hostname: worker`).
6. Verify `/dev/dri` exists and Jellyfin/Tdarr hardware transcoding works (VAAPI).
**Validation:** all pods Running; 12 local-path PVCs Bound; Vaultwarden login works (password safe), Authentik login/forward auth works, Jellyfin/Tdarr health endpoints 200; GPU device visible; etcd 3 members; 3 nodes Ready.
**Rollback:** scale workloads to 0, stop new VM, start old VM, restore its original local-path data (untar staged copy), rejoin, scale up. Old VM retained ≥7 days.
**Impact:** planned outage for media/admin apps during the window (target 30–60 min); no data loss if staging verified.

## C6 — Convert control (VM 121) from NixOS to RHEL 9

**Objective:** replace the first server while preserving secrets-encryption keys and the `.66` API endpoint.
**Dependencies:** C5 complete and stable ≥24h. **Resources:** new RHEL VM on grayson, 2×2 cores, 8080 MiB, 32G disk, static `192.168.0.66`, hostname `control`.
**Security:** **must pre-seed `/var/lib/rancher/rke2/server/cred/encryption-config.json` and `encryption-state.json` before first RKE2 start**, otherwise Secrets cannot be decrypted. SSH/firewalld/SELinux as before. TLS SANs must include .66/.67/.68 and all hostnames.
**Procedure:**
1. Cordon/drain `control` (the API remains served by .67/.68); delete Node; remove etcd member; power off old VM (keep it).
2. Build RHEL VM with static .66; copy staged token and encryption config/state into `/var/lib/rancher/rke2/server/cred/` and `/var/lib/rancher/rke2/server/token` with root-only perms.
3. Install RKE2 as a **joining server** (`serverAddr: https://192.168.0.67:6443`). **Do not run the first-server bootstrap path** — embedded etcd already exists on the other two servers; running it on an empty dir would create a new cluster.
4. Wait for Ready and etcd sync; verify `rke2 secrets-encrypt status` shows `reencrypt_finished` and matching hashes; confirm `kubectl` via .66 works.
**Validation:** 3 nodes Ready; etcd 3 members; all Secrets readable (Flux Kustomizations True, pods Running); public edge routes and Grafana kiosk 200; cert-manager/ACME unaffected; backup timers still active.
**Rollback:** stop new control, start old VM, rejoin with token, remove new etcd member; API continues via .67/.68 during rollback.
**Impact:** brief API endpoint swap; no workload data on this node; highest-risk step, hence last.

## C7 — Retire duplicate CTs after verification

**Objective:** remove duplicate identity/secret services with configs outside Git.
**Dependencies:** C4–C6 stable ≥7 days; new Authentik/Vaultwarden verified. **Resources:** none; appdata tar to the media disk before stopping.
**Security:** retiring reduces attack surface; keep backups; do not delete data.
**Procedure:**
1. Read-only verification for CT 109 (`authentik`), CT 117 (`vaultwarden` at .58), CT 107 (`npmplus` at .27): check DNS names, any client config pointing at their IPs, listener activity, and Traefik/router rules. Confirm no live dependency.
2. Tar each CT's appdata to `/mnt/media/migration-staging/retired-cts/`; record `pct config` output.
3. `pct stop <vmid>` (do not destroy); document each as retired with rollback = start CT.
4. Update docs/runbooks to remove stale references.
**Validation:** no service regression for 7 days; `ss -tlnp` on hosts shows no unexpected listeners; Grafana/Jellyfin/Vaultwarden/Authentik still work.
**Rollback:** `pct start <vmid>`; restore appdata from tar if needed.
**Impact:** none if verification is correct; possible breakage for undocumented clients — hence the 7-day verification window.

## C8 — Final validation and documentation

**Objective:** close the migration with evidence and updated source of truth.
**Procedure:** run `scripts/verify-cluster.sh`; `restic check`; PBS tar listing; confirm 3 RHEL nodes Ready, etcd quorum, secrets-encryption hashes, Flux True, all PVCs Bound, 2FA/SSO working, public TLS valid, backup alerts healthy. Update `docs/architecture.md`, runbook index, networkpolicy audit, backup docs, and the drawio maps to show RHEL guests and Proxmox retained. Commit everything.
**Rollback:** documentation only; revert commit.
**Impact:** none.

## Deferred (explicitly out of scope now)

- Off-host backup copy to PBS host (declined; same-disk risk accepted).
- AWX, HashiCorp Vault, NetBox, second test cluster (deferred).
- VLANs/VRFs, separate management network, redundant ISP/enterprise networking (require hardware).
- ZFS/NVMe-oF/Ceph (unsupported by current hardware; no purchases).
- Replacing Proxmox with RHEL/KVM (declined).

## Rules for execution (when approved)

1. One change per maintenance window; never two unrelated migrations together.
2. Never delete the old VM or CT data until the replacement has passed validation and a hold point.
3. All Git changes validate in CI before merge; Flux applies Kubernetes changes only.
4. Keep credentials in Ansible Vault / SOPS / out-of-band; never in Git or chat.
5. Update documentation and commit after every significant step.

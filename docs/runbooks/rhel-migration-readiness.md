# RHEL + Ansible migration — readiness pack

This is **read-only reconnaissance** gathered on 2026-12-18. Nothing was
changed on any host or workload. This document is the input for the
migration plan; no step below has been executed.

Target OS changed from AlmaLinux to **RHEL 9.9** (2026-12-19; 9.7 is no longer on the Red Hat download site — 9.9 is the current RHEL 9 release), and the container platform changed from K3s to **RKE2 v1.35.12+rke2r1**. Boot ISO is staged at pve `/var/lib/vz/template/iso/rhel-9.9-x86_64-boot.iso` (boot ISO ⇒ packages come from CDN, so registration must succeed in the installer). 9.9 is a point release above the certified 9.7 — no API change, but slightly outside the RKE2 1.35 matrix.

## 1. Current physical/logical topology

Three Proxmox VE hosts in cluster `pool` (PVE 9.1/9.3, kernel 6.17.2-1-pve,
EFI boot, Secure Boot off):

| Host | Address | Role | Guests |
|---|---|---|---|
| `proxmoxgrayson` | `192.168.0.28` | K3s control VM + PBS + most CTs | VM 106 OpnSense (stopped), VM 118 HAOS, VM 121 `nix-control-k8s` (K3s control), CTs 100 PBS, 103 searxng, 104 pihole, 107 NPMplus, 108 wireguard, 109 authentik, 110/116 docker, 111 vikunja, 113 unbound, 115 portainer, 117 old vaultwarden, 119 uptimekuma, 122 openwebui |
| `pve` | `192.168.0.35` | NFS server + `nix-apps-k8s` VM | VM 123 `nix-apps-k8s` (worker, GPU passthrough `hostpci0 00:02.0`, 2×2 cores, 8080 MiB, 44G disk), VM 998 test (stopped); CTs 101, 102, 105 alpine-nextcloud, 112 romm, 114 immich, 120 crafty-controller; Restic repo + media disk |
| `steamdeck` | `192.168.0.74` | K3s server3 VM + Grafana kiosk | VM 124 `nix-k8s-server3` (2×2, 4096 MiB, 32G, q35/OVMF, static `192.168.0.68`); cage+Chromium kiosk on tty1 |

Management workstation: `192.168.0.9` (LAN). SSH from this workstation to the
three Proxmox hosts works with `~/.ssh/homelab_proxmox_ed25519` (root);
`~/.ssh/k3s_ed25519` works for `palantirlarp` on the K3s nodes (password also
known). `grayson` host key was absent from known_hosts; verified via
`StrictHostKeyChecking=no` for this read-only pass.

Storage: PVE OS SSD 477G (root 96G, 68G free); media disk `sdc` 2.7T at
`/mnt/media` (1.4T free after the recent Restic cleanup); PBS datastore at
`192.168.0.25:8007` (39% used); vzdump job 21:00 daily covering
VMs/CTs 102,101,104,105,107,108,110,103,109,116,115,121,123,124, retention
4 daily/7 last/6 monthly.

## 2. K3s cluster state (all 3 nodes `Ready`)

- Version `v1.35.10+k3s1`, NixOS 26.05, containerd 2.2.10-k3s1.
- All three nodes are **servers with embedded etcd** (quorum 2/3); the ring is
  `control`(.66) ↔ `worker`(.67) ↔ `server3`(.68).
- Secrets-encryption: **Enabled**, stage `reencrypt_finished`, all server hashes
  match. Active key `aescbckey-2026-12-12T23:41:02-08:00`. Key material:
  `/var/lib/rancher/k3s/server/cred/encryption-config.json` + `encryption-state.json`
  on each server — **PBS VM-disk restore carries these; an etcd-only restore does
  not**.
- K3s join token: `/var/lib/rancher/k3s/server/token` (root-only, out-of-band,
  never in Git). **Snapshot restore requires the same token.**
- Scheduled etcd snapshots: every 12h, retention 5, under
  `/var/lib/rancher/k3s/server/db/snapshots/` (5 snapshots seen on worker).
- apiserver TLS SANs must include all three IPs and hostnames (currently in
  `nixos/modules/common.nix` drop-in `51-tls-san.yaml`).
- Kubelet GC drop-in (image-gc 80/70, eviction 8%) in `99-storage-gc.yaml`.
- Pods: all Running; HelmReleases: all True; Flux Kustomizations: all True.

## 3. Data that must survive the move (inventory)

### 3.1 In the Restic backup (new repo, verified)
`/mnt/media/restic-k8s`, snapshot `ad3fa092` (2026-12-18, 3.1G stored),
password `/root/.config/restic/media-repo-password` on pve. Source
`/mnt/media/kubernetes` **excluding `media/`** (redownloadable). Contains:

- All NFS CSI PVC directories (`pvc-*` under `/mnt/media/kubernetes`), e.g.
  media-data, Prometheus, Loki, Grafana, Alertmanager, Alloy, geoip, Traefik ACME,
  CrowdSec DB/config, llmcord wiki archive, old test claims.
- `local-path-worker-pvcs.tar` — a tar of the 12 worker node-local PV dirs
  (see 3.2).

Daily backup timer is active again with `--exclude=/mnt/media/kubernetes/media`
and 7/4/6 retention. (Old 985G repo deleted; media disk 48% used.)

### 3.2 Node-local `local-path` PVs on worker (in the tar above)
`/var/lib/rancher/k3s/storage/`: `pvc-0d22c034…` Tdarr config, `pvc-12af2d15…`
Lidarr config, `pvc-334286e9…` Jellyfin config, `pvc-6814544a…` Radarr config,
`pvc-6bf2eb03…` Prowlarr config, `pvc-73eb9b52…` slskd config,
`pvc-7ab59c2b…` Authentik PostgreSQL, `pvc-a9885fc6…` CrowdSec DB,
`pvc-bbbc9cc8…` **Vaultwarden data**, `pvc-e077d1e9…` Sonarr config,
`pvc-f1e8e4e1…` Seerr config, `pvc-f26511f5…` CrowdSec config.
These are **not** on NFS and were never in the old Restic source.

### 3.3 Out-of-band Secrets (names only — values must be recreated on RHEL)
`flux-system/sops-age` (key `age.agekey`), `flux-system/crowdsec-bouncer`,
`flux-system/flux-system` (Flux identity), `kube-system/duckdns-token`,
`kube-system/{control,worker,server3}.node-password.k3s`, `kube-system/k3s-serving`,
`downloaders/gluetun-vpn`, `homepage/homepage-secrets`, `llmcord/llmcord-secrets`,
`llmcord/wikiteam3-cookies`, `monitoring/alertmanager-telegram`,
`monitoring/grafana-admin`, `monitoring/pve-exporter-credentials`,
`vaultwarden/vaultwarden-secrets`, `authentik/authentik-config`,
`authentik/authentik-postgresql`, `crowdsec/crowdsec-lapi-secrets`.

SOPS-encrypted files in Git (7): `apps/llmcord/configmap.yaml`,
`apps/llmcord/wikiteam3.yaml`, `apps/monitoring/{alertmanager,grafana,pve-exporter}-secret.yaml`,
`apps/personal/vaultwarden/secret.yaml`, `infrastructure/authentik/secrets.yaml`.
Age recipient `age1n5qgpdmg936maepsgldpshfhcw2wdqh6hpjjwd7f0rmvr5p4huzs0qcu83`;
**private key** at `~/.config/sops/age/keys.txt` on the workstation (back it up!).

### 3.4 Manual / non-Git configurations (must be re-entered)
- Router: WAN 80/443 forwards to Traefik svclb on `192.168.0.66`; IPv6 inbound
  allows still pending.
- DuckDNS: `fanaticc.duckdns.org` A (in-cluster) and AAAA (external updater);
  token also used by Traefik ACME DNS-01.
- AdGuard DNS (`192.168.0.42`): wildcard `*.home.lab` → nodes; also CoreDNS
  forwarder for `home.lab`.
- PVE firewall rulesets (`hosts/firewall/{cluster,host}.fw`), `datacenter.cfg`,
  `jobs.cfg`, VM/CT configs (all in pmxcfs, not Git).
- Kiosk service unit on steamdeck (`hosts/steamdeck/homelab-control-center.service`).
- PBS datastore at .25 and the `pbss` storage definition/fingerprint.
- CT appdata on grayson/pve (pihole, unbound, searxng, wireguard, vikunja,
  portainer, openwebui, nextcloud, romm, immich, crafty, old vaultwarden/authentik/NPMplus).
  **Decide per service whether to migrate, retire, or leave on a separate host.**

### 3.5 Repo / diagrams
Git remote `https://github.com/FalloutFanaticc/home-lab.git`, HEAD `1d34eac`.
Docs and the five drawio maps are in `docs/diagrams/`; the cluster/apps/edge/
media/storage maps are done. `scripts/bootstrap-flux.sh` covers GitOps
bootstrap (age key name must be `age.agekey`; CrowdSec bouncer secret optional).

## 4. What must be re-expressed for RHEL + RKE2 + Ansible

NixOS files to translate into Ansible roles (read-only inventory above):
`nixos/modules/common.nix` (sshd, qemu-guest, journald limits, fail2ban,
k3s secrets-encryption + tls-san + kubelet GC drop-ins, NFS support, packages),
`nixos/hosts/{control,worker,server3}/node.nix` (hostnames, static IP on
server3, firewall ports 6443/10250/9100/8472 + peer-only 2379/2380/8080,
k3s role/serverAddr/tokenFile/nodeIP/nodeName, VAAPI firmware on worker,
`clusterInit` on control). `configuration.nix` files (users, locale, boot,
packages). Plus the PVE host-level Ansible remediation already scoped in
`docs/audits/proxmox-host-hardening-plan.md` (planned `hosts/ansible/` inventory).

New Ansible roles needed: `common` (users, packages, timezone, journald),
`k3s-server` (binary, config drop-ins, token, etcd membership), `firewalld`
(equivalent of the NixOS firewall rules), `nfs-client`, `docker` (if any CTs
are replaced by containers), `pbs-client`/backup, `sshd-hardening`,
`fail2ban`, `unattended-upgrades`, `crowdsec` (if moved off-cluster),
`kiosk` (cage/Chromium/seatd/wlr-randr for steamdeck).

## 4a. RHEL-specific differences from the AlmaLinux plan

- **Entitlement required.** RHEL needs a Red Hat account with an active
  subscription (the free Developer subscription covers up to 16 systems and
  is sufficient here). `subscription-manager register --activationkey … --org …`
  in the Ansible bootstrap role. **Never put the activation key, org ID, or
  account password in this public Git repo** — store them in Ansible Vault
  with the password kept outside Git, alongside the SOPS age key. No RHEL
  credential has been gathered or recorded in this pack.
- **Repos.** Enable `rhel-9-server-rpms` (base) and optionally `rhel-9-server-optional-rpms`
  / EPEL for packages not in base (e.g. some k3s/containerd helpers). RHEL 10
  is possible but k3s/containerd support is less battle-tested; RHEL 9 matches
  the AlmaLinux 9 baseline the plan was written against.
- **SELinux is Enforcing by default** (Alma would be too, but RHEL is stricter
  in practice). K3s supports SELinux (`selinux: true` config) but needs
  `container-selinux` installed; the containerd/kubelet and local-path volume
  labels need verifying. The safe bootstrap path is `setenforce 0` +
  `SELINUX=permissive` until the workloads are proven, then enforce with the
  proper policies — record this as an explicit migration phase, not a
  permanent disable.
- **firewalld replaces the NixOS firewall rules** from section 4. The
  equivalent is `firewall-cmd --permanent --add-port=6443/tcp`, `10250/tcp`,
  `9100/tcp`, `8472/udp`, `2379-2380/tcp` restricted to peer IPs via rich
  rules, and `8080/tcp` from peer IPs for cAdvisor. Document the rich rules
  in the Ansible role; do not just disable firewalld.
- **crypto-policies / FIPS.** Check `update-crypto-policies --show`; Ansible
  must not enable FIPS (it breaks some TLS/cipher combos). Keep DEFAULT.
- **Package differences.** `nfs-utils`, `nfs-client` equivalent, `vim`,
  `wget`, `curl`, `git`, `qemu-guest-agent` all exist in RHEL 9 base.
- **K3s → RKE2 (2026-12-19 decision):** pin **RKE2 v1.35.12+rke2r1** (same
  Kubernetes 1.35 minor as today, so workload APIs are unchanged). Differences
  to plan for:
  - Paths: `/var/lib/rancher/rke2/server/{node-token,db/snapshots}`,
    `/etc/rancher/rke2/config.yaml`, kubeconfig `/etc/rancher/rke2/rke2.yaml`.
  - RKE2 bundles **Traefik 3.8.1** as a HelmChart (not K3s-managed) — our
    IngressRoutes/Middlewares stay valid, but the ACME/plugin HelmChartConfig
    must be re-applied as an RKE2 HelmChartConfig in `kube-system`.
  - **No klipper-lb ServiceLB** — the Traefik `LoadBalancer` service needs
    **MetalLB** with a pool containing `192.168.0.66`.
  - Default CNI is **canal** (Flannel + Calico policy): NetworkPolicies must be
    re-validated; kube-router caveats go away. Add firewall ports 9345/tcp
    (supervisor) and 9099/tcp (canal health).
  - `local-path` and `metrics-server` are not bundled — deploy explicitly.
  - Snapshot CLI is `rke2 etcd-snapshot` (same cadence/retention plan).
  - Preserve node names — workload pinning (`nodeSelector: kubernetes.io/hostname: worker`) depends on them.
- **Public-repo rule:** RHEL subscription data, activation keys, and any
  registration tokens are credentials and must never be committed here.
  The SOPS age private key is also still only on the workstation.

## 5. Backup/restore gap to close before starting

- PBS age for VM 121/123/124 ≈ 75,000–76,000s (~21h) per Pushgateway — verify
  a recent successful snapshot exists for each of the three VMs before cutover.
- The new Restic repo is on the **same disk** as its source: fine as a
  temporary staging copy during migration, not independent DR.
- Media is intentionally **not** in any backup; if it must move with the
  cluster, budget ~1 TB for a temporary copy (tv 715G, movies 234G, etc.).
- **No spare disk (2026-12-18 decision):** all migration staging lives on the
  single 2.7T media disk on pve (`/mnt/media`, 1.4T free). The Restic repo
  `restic-k8s` (3.1G) is there, and the PBS datastore from CT 100 on grayson
  is being copied to `/mnt/media/pbs-backup/` (datastore.tar, pbs-config.tar,
  snapshot-manifest.txt). This is a **temporary same-disk staging copy** —
  not independent DR. Accept that risk for the migration window.
- **PBS datastore:** 118G in CT 100 on grayson (`/mnt/datastore`, mostly
  `.chunks`); 8/9/7 VM snapshots for 121/123/124 and 16 CT snapshots. The
  CT rootfs is 306G with 120G used, on grayson's local-lvm. Copy stream is
  grayson `pct exec 100 -- tar -C /mnt/datastore` → pve
  `/mnt/media/pbs-backup/datastore.tar`. Verify with `tar -tf` before cutover.
- Media is intentionally **not** in any backup; since there is no spare disk,
  plan to leave `/mnt/media/kubernetes/media` in place and point the new
  RHEL cluster's NFS CSI at the same export rather than copying it. (The
  Proxmox host holding `sdc` therefore must stay alive until the new storage
  is ready — flag this as a sequencing constraint.)

## 6. Credentials / access checklist

- Workstation → PVE hosts: `homelab_proxmox_ed25519` (root) ✓ all three.
- Workstation → K3s nodes: `k3s_ed25519` as `palantirlarp` works on control/worker;
  `.68` intermittently refuses SSH from this workstation (OpenSSH `srclimit`
  penalties after failed logins) — use `.67` as the jump host.
- K3s sudo password is known (do not store in Git).
- Age private key present locally; SOPS recipient public.
- `gh` is authenticated as FalloutFanaticc (for GitOps pushes).
- **Not verified:** PBS API auth (needs `root@pam` password) — get it before
  relying on PBS restore during cutover.

## 7. Readiness verdict

Ready to **plan** the migration: all topology, configs, state, credentials, and
backup locations are inventoried above. No spare disk is needed now — everything
is staged on the one media disk. Remaining prerequisites: (1) verify the PBS tar
copy completes and is readable (`tar -tf`), (2) confirm recent PBS snapshots for
VMs 121/123/124 (watchdog said ~21h old), (3) get PBS API credentials. Leaving
media on `sdc` means old pve must stay up until new storage is ready. After
those, the order is: build RHEL VMs + Ansible roles → join a non-voting k3s
agent → prove parity → migrate local-path data → replace etcd members one
at a time → decommission Proxmox/NixOS. No live changes have been made.

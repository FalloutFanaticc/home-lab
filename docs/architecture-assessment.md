# Homelab architecture assessment and target design (Phase 1–3)

**Status:** reconnaissance and design only. No infrastructure was changed while producing this document. Evidence gathered 2026-12-18/19 from Git, runbooks, and live read-only access.

Reference: the supplied Adams Labs diagram (SaturnNet) — used as principles only, not a shopping list.

## 1. Evidence base — current environment

### 1.1 Physical hardware (validated live, not from old docs)

| Host | CPU | RAM | Storage | NICs | Hypervisor | Role today |
|---|---|---|---|---|---|---|
| `proxmoxgrayson` (.28) | Intel N100, 4c/4t | 11 GiB (9.6 used) | 477G SSD (96G root, ~349G LVM-thin) | `nic0` active on vmbr0; `nic1` free/unused; wifi down | PVE 9.1.1, kernel 6.17.2-1-pve | Control VM 121, HAOS VM 118, PBS CT 100 + 12 CTs, stopped OpnSense VM 106 |
| `pve` (.35) | Intel N100, 4c/4t | 11 GiB (9.4 used) | 477G SSD (96G root, ~349G LVM-thin) **+ 2.7T HDD** at `/mnt/media` (1.3T free) | `nic0` active; `nic1` free; wifi down | PVE 9.1.1, kernel 6.17.2-1-pve | Worker VM 123 (GPU passthrough), NFS server, Restic repo, PBS tar copy, 6 CTs |
| `steamdeck` (.74) | AMD Custom APU 0405, 4c/8t | 11 GiB (6.5 used) | 238G NVMe (69G root, ~141G LVM-thin) | `nic0` active; wifi down | PVE 9.3.1, kernel 7.0.14-30-pve | Server3 VM 124, Grafana kiosk on tty1 |

**Constraints:** all three hosts are small, RAM-constrained (9.4–9.6/11 GiB used on the two N100s), single active LAN NIC each, no ZFS pools anywhere (`zpool list` empty), no managed switch visible, no second active network for management separation. There is **no hardware headroom for enterprise features** (10G, NVMe-oF, VRFs, HA storage) without purchases. The spare `nic1` on the N100s is physically present but unconfigured and needs cabling to a separate network to be useful.

### 1.2 Virtualization topology (live)

- **K3s HA cluster:** VM 121 `control` (.66, 8 GiB/2 cores), VM 123 `worker` (.67, 8 GiB/2 cores, iGPU passthrough `hostpci0`), VM 124 `server3` (.68, 4 GiB/2 cores) — all three are K3s servers with embedded etcd (quorum 2/3), v1.35.10+k3s1 on NixOS 26.05.
- **Dedicated infra services:** CT 100 PBS (.25, 310G disk) on grayson; CT 104 pihole (.42 via DHCP) + CT 113 unbound (.24) provide DNS; router at .1; AdGuard-style role is **pihole**, not AdGuard — documentation calls it AdGuard incorrectly.
- **Legacy/duplicate services still running:** CT 107 NPMplus (.27 — retired from traffic path), CT 109 Authentik (8 GiB), CT 117 Vaultwarden (6 GiB, .58), plus searxng, wireguard, portainer, vikunja, openwebui, uptimekuma, nextcloud, romm, docker CTs — all with configs **outside Git**. New Authentik/Vaultwarden already run in K3s, so CT 109/117 are duplicates.
- **Stopped but reusable:** VM 106 OpnSense (8 GiB/2 cores) on grayson — could become a software router/firewall if it gets NICs; VM 998 test VM; CT 101/102/114/120 stopped.

### 1.3 Kubernetes platform (live)

- 3-node HA embedded etcd; secrets-encryption enabled (`reencrypt_finished`, hashes match, key `aescbckey-2026-12-12…` in `/var/lib/rancher/k3s/server/cred/`); join token at `/var/lib/rancher/k3s/server/token`; 12h etcd snapshots (5 retained).
- **GitOps:** Flux (source/kustomize/helm/notification controllers) tracking `FalloutFanaticc/home-lab` `main` over anonymous HTTPS; `flux-system`, `infrastructure`, `apps` Kustomizations all True. SOPS+age for 7 encrypted manifests; age secret `sops-age` in `flux-system`, private key on the workstation only.
- **Workloads by namespace:** `media` (Jellyfin, Seerr, arr stack, FlareSolverr, Tdarr), `downloaders` (Gluetun+qBittorrent+slskd, VPN kill-switch), `monitoring` (Prometheus, Grafana, Loki, Alloy, Alertmanager→Telegram, cAdvisor, node-exporter, kube-state-metrics, blackbox, pushgateway, pve-exporter, geoip, security-audit), `homepage`, `llmcord`, `crowdsec`, `authentik`, `vaultwarden`, `drawio`; default-deny NetworkPolicies in each; `kube-system` policies exclude Traefik/svclb/CSI by design (verified host-path issue).
- **Edge:** Traefik (K3s HelmChartConfig) on `websecure` with ACME DNS-01 wildcard `*.fanaticc.duckdns.org`, CrowdSec bouncer + AppSec, security headers, rate limits; HTTP→HTTPS for public hosts; Authentik forward auth on admin UIs; Jellyfin/Seerr/Vaultwarden deliberately excluded with documented reasons.
- **Storage:** NFS CSI (`nfs-kubernetes`, `nfs-media`) from .35 export `/mnt/media/kubernetes` (all-squash to uid 1000, root export); `local-path` (node-local, SQLite workloads pinned to worker). **12 node-local PVs on worker** contain Vaultwarden DB, Authentik Postgres, Jellyfin/arr/Seerr/Tdarr configs, CrowdSec DB.
- **Backups:** PBS nightly vzdump of VMs/CTs (21:00, zstd, keep 4d/7/6m, datastore 118G on CT 100) — **stage copy now on `/mnt/media/pbs-backup/` (118G datastore.tar + config + manifest, verified readable, 134,240 tar entries, no errors)**. Restic new repo `/mnt/media/restic-k8s` (3.1G, snapshot `ad3fa092`, media excluded, daily timer active). Both on the **same physical disk** as their source. PBS watchdog reports VM backup ages ~21h.
- **Monitoring/DR:** Prometheus + Grafana + Loki + Alertmanager (Telegram), blackbox cert-expiry probes, backup-age alerts, NetBox/awx/Vault **not** deployed. DR runbooks exist (`dr-rebuild`, `flux-bootstrap-recovery`, `pbs-recovery`, `public-edge`, `networkpolicy`, `authentik`).

### 1.4 Network and security boundaries (live)

- Single flat `192.168.0.0/24`, gateway .1; DNS .42 (pihole) + 1.1.1.1; CoreDNS forwards `home.lab` to .42. No VLANs, no VRFs, no management network, no IDS beyond CrowdSec.
- Firewall layers that exist: PVE cluster `host.fw` (default DROP, key-only SSH, specific peer rules), NixOS guest firewall (6443/10250/9100/8472 + peer-only 2379/2380/8080), K3s NetworkPolicies, Traefik middlewares, Authentik SSO, WireGuard CT 108 (remote access).
- Public exposure: 80/443 forwarded to Traefik; wildcard TLS; CrowdSec; forward auth on admin UIs. Remaining edge gaps: not every IngressRoute carries security headers/CrowdSec, ACME contact is a placeholder, IPv6 inbound allows pending.

### 1.5 Existing automation and source of truth

Git + GitHub Actions (Nix eval, kustomize+kubeconform, promtool, formatting), Flux for Kubernetes, Nix flakes for guests, hand-edited PVE configs for hypervisor/firewall, shell scripts for validation/restore. **Ansible is not implemented yet**; the Proxmox hardening audit already proposes `hosts/ansible/`. PVE firewall configs are copied into `hosts/firewall/` but VM/CT configs, PBS jobs, users/ACLs are not version-controlled. No configuration drift detection.

### 1.6 Outdated documentation and contradictions found

- `backup/README.md`: still references deleted `/mnt/media/restic-repo`; new repo is `restic-k8s`.
- `docs/runbooks/pbs-recovery.md`: says “there is no copy of CT 100”; we now have a 118G PBS datastore tar on the media disk. Also calls pihole “AdGuard”.
- `docs/audits/networkpolicy-audit.md`: says “production K3s cluster (control + worker)” — actually 3 servers since 2026-12-13 (the main README/architecture were updated earlier, this audit was not).
- `docs/audits/storage-remediation.md`: describes old 727G Restic repo and two-node topology; superseded.
- `kubernetes/apps/media/downloader/README.md`: corrected earlier in-session for gluetun/slskd tags; other READMEs may still drift.
- `docs/runbooks/public-edge.md`: says “only intentionally public service is Jellyfin” — now Vaultwarden and Authentik are public too (updated in-session, but check for stale copies).
- `docs/audits/proxmox-host-hardening-plan.md` Phase 0 proposes `hosts/inventory/<host>/` snapshots — not yet created.

## 2. Gap analysis vs Adams Labs principles

| Principle | State | Evidence / decision |
|---|---|---|
| Internet routing/firewall/switching separation | **Missing** | Single router .1, no managed switch, second NICs unused. Adams uses dual Cisco edges + Sophos/ASA + Juniper/CBS switches. Not reproducible without purchases; use software boundaries instead. |
| Network security boundaries | **Partial** | PVE firewall + guest firewall + netpol + Traefik + SSO exist, but one L2 domain. VLANs/VRFs need a managed switch; do not fake segmentation with firewall-only labels. |
| Dedicated infrastructure services | **Partial** | PBS, DNS (pihole+unbound), K3s infra namespaces exist; identity/auth (Authentik) and secrets (SOPS) are in-cluster. Legacy CTs still overlap. |
| Standardized Linux OS | **Partial** | NixOS on 3 VM guests consistent; PVE hosts are PVE 9.1/9.3 mixed. Transition target: RHEL/AlmaLinux guest SOE where it adds value, keep PVE hosts as hypervisors. |
| IaC / Git source of truth | **Partial** | K8s + Nix + firewall copies in Git; PVE VM/CT configs, PBS jobs, users/ACLs not versioned. |
| Automated provisioning/config management | **Partial** | Flux + GH Actions; Ansible absent. Golden images: NixOS VM build in flake `result`. |
| Prod/dev separation | **Missing** | Single K3s cluster; namespaces only. Separate DevNet cluster not justified on 4c/11G hosts. |
| Centralized identity & secrets | **Partial** | Authentik + SOPS/age; no Vault. HashiCorp Vault (Adams) not justified at this scale. |
| Dedicated storage responsibilities | **Partial** | NFS + local-path + PBS + Restic exist; single disk on pve, no ZFS, no replication. ZFS/NVMe-oF/Ceph not supportable on current hardware. |
| Centralized monitoring/logging/inventory | **Partial** | Prometheus/Grafana/Loki/Alertmanager strong; no NetBox, no drift detection, no hardware health (IPMI absent). |
| Documented DR | **Partial** | Runbooks exist; off-host backup missing; PBS stage copy now present. |

**Highest-value improvements (low/no purchase):** Ansible + Git for host config; clean up duplicate CTs; tighten public-edge middlewares; version PVE/PBS configs; independent backup copy of the small Restic repo onto the PBS host (separate physical machine, 173G free) — a real no-purchase DR win; NetBox only if inventory pain becomes real; no AWX (too heavy for 11G hosts); no second K3s cluster; no VLANs until a managed switch exists.

## 3. Proposed target architecture (realistic, hardware-first)

**Governing decision:** keep Proxmox as the virtualization layer — replacing it with RHEL/KVM would remove working HA-style VM management and PBS integration for no measurable gain on this hardware. RHEL/AlmaLinux adoption belongs in the **guest OS and management tooling**, not by removing the hypervisor. This supersedes the earlier “leave Proxmox” idea and follows the reference’s principle of separating roles rather than chasing products.

### 3.1 Physical and virtualization

```mermaid
graph LR
  subgraph Physical
    G[grayson .28<br/>N100 4c/11G<br/>PVE 9.1] 
    P[pve .35<br/>N100 4c/11G<br/>PVE 9.1<br/>2.7T media disk]
    S[steamdeck .74<br/>APU 4c/8t 11G<br/>PVE 9.3]
  end
  subgraph VMs
    C[control .66<br/>K3s etcd]
    W[worker .67<br/>K3s etcd + GPU]
    S3[server3 .68<br/>K3s etcd]
    PBS[PBS .25<br/>CT100 118G]
    DNS[pihole .42 + unbound .24]
    OPN[OpnSense 106<br/>stopped/reusable]
    KIO[eck<br/>kiosk on .74 host]
  end
  G --> C
  G --> PBS
  G --> DNS
  G --> OPN
  P --> W
  P --> NFS[/mnt/media NFS/]
  S --> S3
  S --> KIO
```

### 3.2 Logical network (boundaries possible today)

```mermaid
graph TD
  WAN[WAN .1 router] -->|80/443 NAT| T[Traefik svclb :66]
  T -->|websecure TLS + CrowdSec| PUB[public: authentik / jellyfin / vaultwarden]
  T -->|web + forward auth| LAN[*.home.lab admin UIs]
  LAN --> AK[Authentik @ auth.home.lab]
  subgraph Flat L2 192.168.0.0/24
    MGMT[PVE mgmt + SSH key-only]
    DNS[pihole .42 / unbound .24]
    NFS[NFS .35]
  end
  AK --> K8S[K3s pods: default-deny netpol]
  K8S --> NFS
  OPN[OpnSense VM<br/>optional future] -.->|if cabled+trunked| VLANs[VLANs later]
```

No VRFs/VLANs now: no managed switch evidence and no free NIC cabling..Intentional boundaries today = router/PVE firewall/guest firewall/netpol/Traefik/SSO. Network segmentation is the first hardware-dependent improvement (needs a managed switch); document it as a future phase, not a current claim.

### 3.3 Compute / platform

- **K3s (keep)** — already HA, GitOps, network policies, low footprint. RKE2 offers FIPS/compliance and different defaults, but would mean a cluster rebuild with zero benefit to these workloads; not justified. One cluster only; prod/dev separation via namespaces + policies (no DevNet cluster on 11G hosts).
- **Guest OS standardization** — introduce a minimal RHEL/AlmaLinux SOE VM template for *new* infrastructure VMs (PBS replacement, DNS, Ansible control node) managed by Ansible; keep NixOS for the three K3s nodes until a staged, per-node rebuild (the earlier RHEL migration plan) is approved. Do not convert all hosts at once.
- **Automation ownership** — Git = source of truth; GitHub Actions = validate; Flux = K8s reconcile; Ansible = OS/PVE-adjacent config and drift checks. One automation framework (Ansible), no AWX unless multi-user delegation is needed (it is not). Ansible control node can be a small VM or the workstation.

### 3.4 Storage

- Keep NFS CSI + `local-path` as-is; export only a dedicated Kubernetes subtree instead of `/` when a verified maintenance window allows (data preserved, rollback documented).
- No ZFS/Ceph/NVMe-oF: no spare disks, no 10G, no ZFS pools, no memory for Ceph.
- Backups: PBS (VM/CT) + staged PBS tar on the media disk + Restic `restic-k8s` on the same disk; next improvement is a small encrypted copy of the Restic repo to the PBS host (separate machine, 173G free) — no purchase, real off-host copy. Keep media redownloadable/outside Restic by explicit decision.

### 3.5 Security and identity

- Keep Authentik as IdP + forward auth, SOPS+age for Git secrets, CrowdSec at the edge.
- Add security-headers/CrowdSec to **every** public/hosted IngressRoute, rotate the ACME contact, enable IPv6 inbound allows.
- SSH hardening already on PVE hosts; extend to new RHEL guests (key-only, sudo, firewalld, SELinux enforcing where supported).
- Vault (Adams) not adopted: SOPS+age + Authentik cover the need at this scale with far less operational cost.

### 3.6 Monitoring, inventory, DR

- Prometheus/Grafana/Loki/Alertmanager already own monitoring/logging/alerting; add node/PBS/host metrics (pve-exporter exists), backup-age and cert-expiry alerts already present.
- NetBox: defer — maintain a static inventory in Git (`docs/inventory/`) first; adopt NetBox only if dynamic inventory becomes necessary. AWX: defer. Config drift: Ansible `--check` + Git diffs.
- DR: PBS tar verified; Restic verified; etcd snapshots + token + age key documented. Next: off-host copy of the small Restic repo to PBS host and a documented restore drill.

## 4. Migration methodology (phases, no execution yet)

1. **Phase 1 — Reconnaissance:** this document. Complete.
2. **Phase 2 — Assessment:** gap analysis above. Complete.
3. **Phase 3 — Target design:** above; needs your review.
4. **Phase 4 — Migration plan (next deliverable):** for each change, objective/dependencies/resources/security/procedure/validation/rollback/impact. Software-only changes first (middlewares, config versioning, cleanup of duplicate CTs after verification, Ansible roles).
5. **Phase 5 — Incremental implementation:** one layer at a time, validate, document, commit. Never mix unrelated migrations.

## 5. Review questions before Phase 4

1. Confirm keeping Proxmox as hypervisor (recommended) vs replacing with RHEL/KVM.
2. Choose guest OS policy: RHEL everywhere vs RHEL for new infra + keep NixOS K3s nodes for now (recommended).
3. Confirm duplicate CT 109 Authentik / CT 117 Vaultwarden / CT 107 NPMplus can be retired after verification.
4. Approve off-host copy of the Restic repo to the PBS host (no purchase) as the first DR improvement.
5. Confirm VLAN/VRF work is deferred until a managed switch exists.
6. Confirm no AWX, no Vault, no NetBox, no second K3s cluster for now.

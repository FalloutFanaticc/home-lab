# Homelab Infrastructure Audit

- **Date:** 2026-12-12
- **Scope:** Git repository (`FalloutFanaticc/home-lab`, HEAD `7329832` at audit time, plus all branches/history spot-checked) and the live K3s cluster (2 nodes: `control` + `worker`), Proxmox hypervisor (partial, read-only), and the public exposure path for Jellyfin.
- **Method:** Read-only inspection only (`kubectl get/describe/logs/top`, `exec` with read commands, file reads, curl probes). No resources were modified, restarted, or deleted for this audit. Secret values were never printed; secrets are referenced by name/type only.
- **Severity key:** CRITICAL = compromise or catastrophic data-loss risk. HIGH = serious vulnerability, isolation failure, or missing critical safeguard. MEDIUM = security/reliability weakness. LOW = minor issue / technical debt. INFORMATIONAL = observation.

---

## 1. Executive summary

This is a small, personally operated homelab: a 2-node K3s cluster (single-server control plane + one worker nested in a Proxmox VM) running a media stack (downloaders, *arr suite, Seerr, Jellyfin, Tdarr), Homepage dashboard, a Prometheus/Grafana/Loki monitoring stack, and CrowdSec. GitOps (Flux + Kustomize + Helm) is in place, the media images are digest-pinned, and Kubernetes Secrets in Git are correctly SOPS/age-encrypted. Those are genuine strengths.

The critical weaknesses are not exotic CVEs; they are **recoverability and concentration of risk**:

1. **There is no verified, independent backup of the cluster’s state.** The only Kubernetes-relevant backups are a Restic job writing to the *same disk* it protects and a Proxmox backup job whose target (PBS at `192.168.0.25`) is currently unreachable — and that job excludes VM 123, which hosts the worker node and therefore most application databases (local-path PVCs). Loss of the Proxmox host, its single media disk (87% full), or the control node is currently an unrecoverable event for most state.
2. **Everything is a single point of failure:** one hypervisor, one media disk (no redundancy), one etcd member, one CoreDNS replica (on the worker), one Traefik replica, single-replica workloads throughout, and a wildcard DNS record pointing only at the worker.
3. **The public Jellyfin path depends on unmanaged components** — an NPMplus instance whose config is not in Git (and not reachable for administration from the cluster’s credentials), a temporary `socat` bridge container on CT101, router/DuckDNS outside Git — and its TLS certificate expires **2026-12-18** with renewal entirely outside the audited configuration.
4. **Blast radius is flat:** Jellyfin and Tdarr run privileged, cAdvisor runs privileged with hostNetwork and broad host mounts, there are no NetworkPolicies outside `flux-system`, no Pod Security Standards labels, and most pods can mint/use default service-account tokens. Compromising one media app (e.g. a Jellyfin plugin RCE) plausibly yields node root on the worker, from which all other worker workloads, PVCs, and cluster credentials are reachable.
5. **Rebuildability is partial:** NixOS configs and Flux manifests exist in Git, but the Proxmox VM definition (hostpci passthrough/q35), worker i915 firmware fix, NPMplus/DuckDNS/router configuration, AdGuard DNS config, and several live-only Secrets exist only on the machines themselves. A from-scratch rebuild from Git alone would not reproduce today’s working system.

Maturity by area: **App GitOps — good. Secrets hygiene (in Git) — good. Perimeter/WAF — implemented but detection-only/unproven. Monitoring existence — good, alerting depth — poor. Backup/DR — poor. Reproducibility — poor. Isolation/privilege — poor.**

---

## 2. Findings

### CRITICAL

#### F-01 — No independent, verified backup of cluster/app state; backup target currently down
- **Severity:** CRITICAL
- **Affected:** etcd (control node), all `local-path` PVCs on worker (prowlarr/sonarr/radarr/lidarr/seerr/jellyfin/tdarr/crowdsec DBs), monitoring PVCs, Proxmox VMs/CTs
- **Evidence:**
  - `docs/architecture.md:42`: “The current Restic job backs up `/mnt/media/kubernetes` to a repository on the **same physical storage device**… does not protect against loss of the host or disk.”
  - `docs/architecture.md:44`: independent destination, app-consistent dumps, and restore drills are still *needed* (i.e. absent).
  - Proxmox `jobs.cfg` (live): nightly vzdump `schedule 21:00 … storage pbss … vmid 102,101,104,105,107,108,110,103,109,116,115` — **VM 123 (the K3s worker) is not listed**.
  - PBS target `192.168.0.25` is currently unreachable: `ping` 100% loss, `curl https://192.168.0.25:8007` → `000` (verified from hypervisor). Homepage logs corroborate: `EHOSTUNREACH 192.168.0.25:8007`.
  - Cluster inventory: no Velero/Restic/Kopia workloads, no backup CronJobs in-cluster (only K3s Helm install jobs). All Deployments are single-replica (§F-02).
  - `local-path` PVs (Delete reclaim policy) hold the SQLite databases for the entire *arr/Seerr/Jellyfin/Tdarr stack and CrowdSec LAPI (`kubectl get pv`: 8 `local-path` PVs, `Delete`). Their data lives on VM 123’s 32G disk — the one guest excluded from host backups.
- **Impact:** Disk failure, hypervisor loss, accidental PVC deletion (`Delete` reclaim), or ransomware/operator error destroys app databases, users, watch state, requests history, and — for etcd on control — the cluster itself, with no tested restore path. The same-disk Restic copy only helps against accidental deletion, not device/host loss.
- **Remediation:** (1) Restore/replace PBS and add VM 123 to the vzdump job; (2) add application-consistent backups: scheduled SQLite dumps (`sqlite3 .backup` / `VACUUM INTO`) of jellyfin/arr/seerr/tdarr DBs plus etcd snapshot (`k3s etcd-snapshot`) to an off-host target; (3) perform and document a restore drill; (4) change `local-path` PVCs to `Retain` or explicitly accept/document Delete semantics. Verify Restic repository checks (`restic check`) on a schedule.
- **Downtime:** None for adding backups (brief I/O load). Switching reclaim policies on existing PVs requires PV/PVC recreation per volume (pod restart each).
- **Side effects:** Backup I/O load on the single media disk; off-site target needs credentials/network path design.

#### F-02 — Total concentration: one hypervisor, one disk, one etcd member, one of everything
- **Severity:** CRITICAL (catastrophic-loss risk; see F-01 for the backup half)
- **Affected:** Entire platform
- **Evidence:**
  - Live inventory: 2 nodes (`control`, `worker`); **every** Deployment in the cluster has `replicas=1` (verified via `kubectl get deploy -A -o jsonpath` — coredns, traefik, LAPI, all apps, all monitoring).
  - Control node is the only etcd member (K3s server, `nixos/hosts/control/configuration.nix:84-87`); loss = loss of cluster state.
  - Worker runs nested inside Proxmox VM 123 (`qm config 123`: 4 vCPU, 8080 MB, 32G disk, `hostpci0` + `machine: q35` added manually). VM 123 disk at **78%** (`df` in worker pod: 22G/28G used).
  - Media disk `/dev/sdb1`: **87% used, 341G free** (`df` on hypervisor); SMART overall-health `PASSED` (single check) but there is no redundancy (no RAID/ZFS/mirror in NixOS configs — grep for `zfs|raid|mdadm|lvm` in `nixos/` returns nothing; single `ext4` mount).
  - DNS: wildcard `*.home.lab` resolves only to `192.168.0.67` (worker) via AdGuard `192.168.0.42` (verified from control: even `totally-fake-xyz.home.lab` → `.67`). Worker down ⇒ all `*.home.lab` names dead even though Traefik also runs on control.
- **Impact:** Any one of: hypervisor failure, sdb failure, control-node failure, VM 123 failure, or worker failure takes down most or all services; several also destroy state (see F-01). Disk-full trajectories (worker root 78%, media 87%) will eventually wedge the worker VM and NFS writes cluster-wide.
- **Remediation:** Accept single-host risk explicitly or mitigate the cheap parts first: disk alerts at 80/90% (see F-09), prune VM 123 disk (images/logs), expand media disk or migrate to redundant storage, consider etcd backup + a standby control plane when hardware allows, run CoreDNS on both nodes (see F-08), and point `*.home.lab` at both node IPs.
- **Downtime:** Storage migration would need a maintenance window; alerting/DNS changes need none.
- **Side effects:** Cost/complexity of redundant hardware; DNS round-robin may need client affinity care for Traefik (svclb already handles per-node).

### HIGH

#### F-03 — Public Jellyfin depends on unmanaged components; certificate expires 2026-12-18
- **Severity:** HIGH
- **Affected:** `jellyfin.fanaticc.duckdns.org` (the only intentionally public service)
- **Evidence:**
  - Live TLS leaf (via `openssl s_client` from hypervisor): `NotBefore Dec 11 2026`, **`NotAfter Dec 18 2026`** — a ~7-day certificate. Renewal is handled inside NPMplus on `192.168.0.27`, whose configuration is **not in Git** and which is not administrable with cluster credentials (SSH denied for all local keys/users — verified).
  - Request path is: Internet → router → NPMplus (`.27`, TLS termination) → `jf-fwd` socat container on CT101 (`docker ps`: `jf-fwd Up … 8096->8096`, created manually during migration, not declarative) → Traefik `.66:80`. The Traefik-side DuckDNS route *is* in Git (`kubernetes/apps/media/jellyfin/jellyfin.yaml`, IngressRoute), but the two hops in front of it are not.
  - `docs/architecture.md:42-44` already flags independent-destination/restore gaps; the NPMplus/DuckDNS/router layer has no equivalent documentation in-repo (grep for `duckdns` in tree finds only the Traefik host match and Jellyfin runbook notes).
- **Impact:** If the socat container dies, CT101 is retired, NPMplus is rebuilt, or ACME renewal fails (DNS challenge path is outside Git and untested from here), public Jellyfin goes down or serves an expired cert within days. Rebuilding the public path from Git alone is currently impossible.
- **Remediation:** Bring the edge into GitOps: either (a) document + codify NPMplus (config export / IaC) and remove the socat bridge by repointing NPMplus to `192.168.0.66:80` directly (Traefik already matches the DuckDNS host), or (b) terminate DuckDNS TLS in Traefik `websecure` with a cert-manager/ACME issuer inGit and forward 443 at the router to the cluster. Add cert-expiry alerting (F-09) regardless — a 7-day cert leaves almost no slack.
- **Downtime:** Edge cutover needs a short window; the NPMplus repoint itself is minutes.
- **Side effects:** Option (b) changes the public entry IP/path and needs router changes; option (a) keeps NPMplus as a permanent unmanaged dependency unless also codified.

#### F-04 — Control node NFS divergence silently stranded writes (root cause unpatched)
- **Severity:** HIGH
- **Affected:** `downloaders/downloader-stack` (was on control; now pinned to worker as mitigation), any future control-node pod mounting `media-data`
- **Evidence:**
  - Reproduced live during operations: files created via the control node’s NFS mount (e.g. a 6.4 GB Coraline download + a probe file) were **visible only to the control-node client** — absent from the hypervisor filesystem, absent from the worker node’s mount, and absent after `sync`. Server-side `find /mnt/media -iname "*coraline*"` (full disk) found nothing; the data existed only in the control kernel’s NFS cache/superblock view.
  - Consequences observed: Radarr (worker) reported “No files found are eligible for import” for a torrent Qbit (control) showed complete and seeding; a truncated 148 MB import had to be discarded.
  - Mounts verified identical in spec (`192.168.0.35:/media/downloads/qbittorrent`, NFSv4.1) on both nodes (`/proc/mounts`); `media-data` PVC (`pvc-9c44aae4…`, `nfs-media`, Retain) is shared. The storage class sets no client cache options (`kubernetes/infrastructure/storage/nfs-csi/helmrelease.yaml`, `nfs-media` mountOptions = `nfsvers=4.1` only), and the export on the hypervisor is the filesystem root `/mnt/media/kubernetes` with `crossmnt` (`/etc/exports`, verified live) — a broad, bind-mount-heavy tree where per-client divergence has already occurred once.
  - Mitigation in place: downloader-stack pinned to worker (`kubernetes/apps/media/downloader/deployment.yaml` nodeSelector; live pod on worker). Root cause (stale/detached superblock on control after server-side mount/bind changes) was not repaired.
- **Impact:** Silent data divergence/loss for anything written from control-mounted NFS PVCs. Note the extent is **not fully bounded**: control also hosts pods using `nfs-kubernetes` PVCs (e.g. Prometheus/Grafana/Loki data on control) — whether their writes are affected was not verified (see §7).
- **Remediation:** (1) Keep media-writing workloads off control (done for downloaders); (2) add conservative mount options (`actimeo=10` or `lookupcache=none` on the media PV — requires PV recreation/downtime, see F-13) and re-verify cross-node visibility with a probe-file test after any server mount/bind change; (3) root-cause the hypervisor bind-mount/export layout so the served tree is stable across reboots; (4) periodically probe-verify cross-node visibility in monitoring.
- **Downtime:** PV recreation (if chosen) needs a media maintenance window. Node pinning alone was zero-downtime beyond one rollout.
- **Side effects:** `lookupcache=none` increases NFS server load (acceptable at this scale); pinning reduces scheduling flexibility (intentional here).

#### F-05 — Privileged containers + flat network = node compromise from any media-app bug
- **Severity:** HIGH
- **Affected:** `media/jellyfin`, `media/tdarr` (privileged), `monitoring/cadvisor` (privileged + hostNetwork + hostPath `/`, `/sys`, `/run`, `/dev/kmsg`, `/dev/disk`), `crowdsec/crowdsec-agent` (hostPath `/var/log` DaemonSet), `downloaders/downloader-stack` (NET_ADMIN, `/dev/net/tun`), CSI components (hostNetwork/SYS_ADMIN — expected for CSI, noted for completeness)
- **Evidence:**
  - Live security-context inventory (`kubectl get deploy,statefulset,daemonset -A -o json` parsed): privileged = `jellyfin`, `tdarr`, `cadvisor`, `csi-nfs-controller/nfs`, `csi-nfs-node/nfs`. In Git: `kubernetes/apps/media/jellyfin/jellyfin.yaml:48`, `tdarr.yaml:48` — added because the container device cgroup otherwise blocks `/dev/dri` (VAAPI verified working only privileged).
  - `monitoring/cadvisor.yaml:16,34,71-99`: `hostNetwork: true`, `privileged: true`, hostPath mounts of `/`, `/run`, `/sys`, docker/containerd dirs, `/dev/kmsg`.
  - NetworkPolicies exist **only** in `flux-system` (3, from Flux bootstrap). `kubectl get networkpolicy -A` shows none for media/downloaders/monitoring/crowdsec/homepage. No namespace Pod Security labels (`pod-security.kubernetes.io/enforce` = `<none>` on all namespaces).
  - ServiceAccounts: most workloads use the namespace `default` SA with token automount left at the (true) default; only a few SAs are dedicated (`homepage`, Flux controllers, Alloy, CSI). 83 ClusterRoles / 67 ClusterRoleBindings cluster-wide (mostly K3s built-ins, but the default-token population is broad).
- **Impact:** Jellyfin/Tdarr are internet-facing (Jellyfin) plug-in-rich apps (Enhanced, SeerrFin, JavaScript Injector, File Transformation plugins observed live). A plugin/app RCE in a privileged Jellyfin pod → worker-node root via `/dev/dri`+privileged → read every local-path PVC (all app DBs + API keys), steal SA tokens, pivot to control node and the Proxmox LAN. cAdvisor compromise similarly yields host access on both nodes.
- **Remediation:** Prefer device-plugin-free targeted allowances over full privileged where possible (e.g. `capabilities` + device cgroup rules via DaemonSet registrar, or accept privileged but add compensating controls): NetworkPolicies default-deny + allow only needed flows (arr↔qbit, Jellyfin↔arr APIs already in-cluster, egress rules), dedicated SAs with `automountServiceAccountToken: false` for app pods that don’t need the API, Pod Security Standards (`restricted` where feasible, `privileged` only for the named exceptions), readOnlyRootFilesystem where apps allow, drop ALL caps.
- **Downtime:** Policy introduction needs careful allow-listing (risk of breaking arr↔downloader flows if rules are wrong) — stage with audit/monitor first.
- **Side effects:** VAAPI without privileged may require a device-plugin DaemonSet (new component); stricter PSS may break lsio images that expect root init (they drop to abc via s6 — test per app).

#### F-06 — LAN-trusted unauthenticated admin surfaces (Prometheus, Homepage, Traefik API)
- **Severity:** HIGH (LAN) / MEDIUM (internet — not directly exposed)
- **Affected:** `monitoring/prometheus` (NodePort 9090, no auth), `homepage/homepage` (no auth), Traefik dashboard/API (internal entrypoint), Grafana NodePort 3000 (auth on, but LAN-reachable)
- **Evidence:**
  - Services inventory: `grafana NodePort 3000`, `prometheus NodePort 9090` — reachable from any LAN device (and from any compromised LAN/pod). Prometheus has no authentication layer in `kubernetes/apps/monitoring/prometheus.yaml` / `prometheus-config.yaml` (no basic-auth, no proxy auth; admin API/lifecycle endpoints are part of Prometheus by default).
  - Homepage: no auth configuration in `kubernetes/apps/homepage/deployment.yaml`; it renders Proxmox/PBS/Portainer widget data (tokens held server-side in `homepage-secrets`) to any LAN visitor and is itself reachable at `homepage.home.lab`.
  - Traefik: `--api.dashboard=true` (chart arg, live `kubectl get deploy traefik` args) on the internal `traefik` entrypoint (:8080). No IngressRoute publishes it (verified route list), and the Service publishes only 80/443 — so exposure is cluster-internal only today.
  - Mitigating factor: none of these is published via Traefik/NPM to the internet (verified IngressRoute list); the risk is LAN-local (guest Wi-Fi, IoT VLAN, or a compromised LAN device) plus pod-to-pod reachability (F-05).
- **Impact:** LAN attacker/rogue device gets monitoring topology, query/admin access to Prometheus (data deletion via TSDB admin APIs where enabled), dashboardrecon, and a foothold for lateral movement to Grafana/Proxmox widgets.
- **Remediation:** Put Prometheus/Grafana behind Traefik with forward-auth or at minimum bind NodePorts off (ClusterIP + `*.home.lab` routes only); add Homepage authentication (forward-auth or basic-auth middleware); disable Traefik dashboard (`--api.dashboard=false`) unless needed. Document the LAN-trust assumption explicitly if accepted.
- **Downtime:** None material; route changes roll Traefik apps only.
- **Side effects:** Auth proxies add a login step for dashboards; ensure widget/API access for Homepage server-side calls still works.

### MEDIUM

#### F-07 — CrowdSec WAF is detection-only and produced no alerts on probes
- **Severity:** MEDIUM
- **Affected:** `jellyfin.fanaticc.duckdns.org` WAF posture; `crowdsec/*`, Traefik bouncer middleware
- **Evidence:**
  - AppSec config in `kubernetes/infrastructure/security/helmrelease.yaml`: `default_remediation: alert`, CRS (`crowdsecurity/crs`) out-of-band, plugin `crowdsecAppsecFailureBlock/UnreachableBlock: false` (`kubernetes/infrastructure/traefik/middlewares.yaml`) — by design nothing is blocked by the WAF.
  - Live probes (SQLi, XSS, traversal, combined payload, sqlmap UA) all passed through to Jellyfin; `cscli alerts list` remained empty. AppSec metrics confirm inspection is happening (`cs_appsec_reqs_total` from Traefik source IP, 42+ requests), so the gap is threshold/scenario tuning, not wiring.
  - LAPI mode **is** enforcing (live decision queries verified; CAPI bans would block) — the gap is specifically WAF alerting/blocking.
- **Impact:** False sense of WAF coverage; exploitation attempts against Jellyfin are logged at best (metrics) but not alerted/blocked today.
- **Remediation:** Tune CRS anomaly thresholds/paranoia for Jellyfin APIs, install the relevant AppSec scenarios so out-of-band CRS detections become alerts, then flip `default_remediation: ban` (and consider moving CRS in-band) after a soak period. Add an alert on AppSec detection metrics.
- **Downtime:** None to tune; enabling blocking risks false positives on legitimate API clients — soak in detection first (current state).
- **Side effects:** Stricter CRS can break legitimate Jellyfin clients (search params, plugin APIs) — test with real clients during soak.

#### F-08 — CoreDNS single replica on the worker; wildcard DNS points only at worker
- **Severity:** MEDIUM
- **Affected:** Cluster DNS, all `*.home.lab` resolution
- **Evidence:** `replicas=1` for `kube-system/coredns` and the sole pod is on **worker** (pod inventory). AdGuard (`192.168.0.42` in `kubernetes/infrastructure/configs/coredns-custom.yaml`) answers `*.home.lab` → `192.168.0.67` only (verified with a nonsense name). Control node’s resolver chain depends on the worker’s CoreDNS for cluster names and on AdGuard for `home.lab`.
- **Impact:** Worker/VM123 outage kills cluster DNS (service discovery for control workloads too) and all `*.home.lab` LAN addressing, even though Traefik/ingress also runs on control.
- **Remediation:** Run CoreDNS replicas on both nodes (K3s `coredns` replica count via HelmChartConfig), and answer `home.lab` with both node IPs (AdGuard rewrite/dual A records) — requires AdGuard config access (outside Git today, F-11).
- **Downtime:** CoreDNS replica addition is rolling, no downtime.
- **Side effects:** Dual-A DNS for Traefik is already how svclb works; clients may stick to a dead node briefly until caches expire.

#### F-09 — Monitoring exists, alerting is minimal; silent failures observed
- **Severity:** MEDIUM
- **Affected:** `monitoring/*`, Flux, nodes/disks/certs/backups
- **Evidence:**
  - Prometheus rules (in full): only `PrometheusTargetDown` (warning) and `PrometheusConfigReloadFailed` (critical) — `kubernetes/apps/monitoring/prometheus-config.yaml:72-92`. No rules for node saturation, disk >85%, cert expiry, backup failure, Flux staleness, etcd health, or NFS errors.
  - Alertmanager: single Telegram receiver (`alertmanager-config.yaml` route→telegram, repeat 4h); no dead-man’s switch — if the bot token/chat or internet egress breaks, the cluster goes silent. (Secret itself is SOPS-encrypted; delivery itself was **not** end-to-end verified in this audit.)
  - Observed blind spots that no alert fired for (because no rule exists): media disk at 87%, worker root disk at 78%, PBS unreachable while nightly PVE jobs presumably fail, Jellyfin cert expiry in ~6 days, NFS client divergence on control (F-04), Qbit IP-ban loop (only visible in Homepage logs).
  - Loki retention is 7 days (`loki-config.yaml:35` `retention_period: 168h`) — short for post-incident forensics.
  - Flux: `notification-controller` runs but **no `Alert`/`Provider` resources exist in Git** (`clusters/homelab/` grep: none) — Flux reconciliation failures rely on someone noticing dashboard states.
- **Impact:** Slow-burn failures (disk full, cert expiry, backup failure, silent NFS divergence) are discovered by users, not monitoring.
- **Remediation:** Add rules for: node disk >80/90%, media disk via node_exporter/custom collector, cert expiry <14d (blackbox/probe or cert-manager metrics), PBS/backup job absence (dead-man’s switch), Flux `Ready=False` (kube-state-metrics already available via Prometheus — verify scrape), etcd raft/apiserver health. Extend Loki retention to 30d. Add a second notification path or periodic test alert.
- **Downtime:** None.
- **Side effects:** Alert fatigue if thresholds are naive; start with disk/cert/backup rules only.

#### F-10 — Supply-chain: mutable tags and floating `slskd:latest`
- **Severity:** MEDIUM
- **Affected:** `downloaders/downloader-stack` (slskd), `monitoring/*`, `homepage`, Flux components
- **Evidence:**
  - Live + Git: `slskd/slskd:latest` (`kubernetes/apps/media/downloader/deployment.yaml:81`) — every pod restart can silently change the Soulseek client version (this exact mechanism caused the Gluetun DNS-semantics surprise on `:latest`, now pinned to `v3.41.3`).
  - Version-tagged (mutable) images elsewhere: homepage `v2.9.1`, Grafana `12.1.0`, Prometheus `v3.5.0`, Loki `3.5.1`, Alloy `v1.22.0`, cAdvisor `v0.52.1`, alertmanager `v0.35.1`, pve-exporter `3.12.0`, renderer `3.12.6` (all `kubernetes/apps/monitoring/*.yaml`, `homepage/deployment.yaml:30`); Flux components in `clusters/homelab/flux-system/gotk-components.yaml` are version-pinned by tag (generated file, expected).
  - Contrast (good): all media apps are digest-pinned (arr suite, Seerr, Jellyfin, Tdarr, FlareSolverr, Qbit) — verified in manifests.
- **Impact:** A compromised/re-pushed mutable tag (or an upstream breaking change) rolls out automatically on restart; reproducibility and rollback precision suffer outside the media stack.
- **Remediation:** Pin by digest everywhere (automate with Renovate/Flux image automation or manual digest bumps), especially `slskd`. Keep the Gluetun pin.
- **Downtime:** None (rollout per app).
- **Side effects:** Digest bumps become a deliberate change step (desired).

#### F-11 — Reproducibility gaps: manual host/edge steps not in Git
- **Severity:** MEDIUM
- **Affected:** Proxmox VM 123 definition, worker i915 firmware, NPMplus/DuckDNS/router, AdGuard DNS, live-only Secrets, in-PVC app config patches
- **Evidence:**
  - VM 123 live config has `hostpci0` + `machine: q35` (added manually via `qm set` during VAAPI work); **no Proxmox/Terraform/IaC for VMs exists in the repo** (grep: no `qm`/`terraform`/`pve` provisioning code; `nixos/` covers guests only).
  - Worker VAAPI works because i915 firmware files were copied into `/lib/firmware/i915/` on the live node and the device rebound (kernel log evidence: GuC/HuC loaded after fix). Declarative config has **no** firmware enablement (grep `firmware` in `nixos/` → only the commented proxy template). A worker rebuild recreates the wedged-GPU failure.
  - Secrets that exist only live (names verified, values never inspected): `homepage-secrets`, `gluetun-vpn` (Proton key), `crowdsec-bouncer`, chart-generated `crowdsec-lapi-secrets`, `sops-age`, K3s node-password secrets. Of these, only SOPS-encrypted manifests are reproducible; the rest must be re-created out-of-band on rebuild (some are regenerable from the apps themselves, e.g. Homepage keys — but that procedure is not written down as a runbook; `docs/runbooks/README.md:5-6` lists required runbooks that don’t exist yet).
  - In-PVC manual patches not in Git: Jellyfin Enhanced `JellyseerrUrls`→`seerr.home.lab` (in PVC XML), Qbit `AuthSubnetWhitelist`/`listen_port`/`upnp` changes + `.bak-hpfix*` files on the NFS config volume, Seerr `jellyfin` endpoint rewrite in its `settings.json` (PVC).
  - LAN edge: AdGuard wildcard config, NPMplus proxy hosts/certs, router forwards/DuckDNS updater — none in Git (host `.42`/`.27` not even inventoried in docs beyond Homepage links).
- **Impact:** “GitOps” currently reproduces applications, not the platform. Host loss = manual archaeology to rebuild the network edge, GPU path, and secrets.
- **Remediation:** Write the missing runbooks (listed in `docs/runbooks/README.md`): Flux bootstrap, secret re-provisioning (per-secret source/regeneration), VM 123 creation incl. hostpci/q35/OpenCore details, NPMplus/AdGuard export-to-Git, firmware packaging in NixOS (`hardware.enableRedistributableFirmware` or explicit firmware package). Prefer making each manual step declarative (NixOS option, Flux manifest, or documented one-time command).
- **Downtime:** None to document/export; codifying edge components is a change window.
- **Side effects:** Storing edge configs in Git must keep credentials SOPS-encrypted (existing pattern works).

#### F-12 — NixOS/node baseline gaps
- **Severity:** MEDIUM
- **Affected:** `control` + `worker` nodes (`nixos/`)
- **Evidence:**
  - `nixos/modules/common.nix:3-6`: OpenSSH enabled, `PermitRootLogin = "no"`, but **no `PasswordAuthentication` hardening** — `docs/architecture.md:52` itself notes password auth “remains a deployment decision until verified.” Both nodes have a `wheel` user (`palantirlarp`, `hosts/*/configuration.nix:51-56` / `:18-22`) — sudo + potential password SSH on LAN is the admin path.
  - No `system.autoUpgrade`, no firmware enablement, no disk redundancy (single ext4 root per hardware-config), `swapDevices` present in generated hardware configs (k3s on swap is normally undesirable; live swap usage not verified — see §7).
  - `hosts/control/configuration.nix:8-11` imports only `hardware-configuration.nix` — `hosts/control/node.nix` (hostname, firewall ports 6443/10250/8472) is **not imported** by the control config (worker’s does import its `node.nix`). Live firewall posture therefore relies on K3s module defaults rather than the declared file — declarative drift.
  - `allowUnfree = true` on both; NetworkManager on servers (vs `networking.useDHCP`/static — operational choice, noted not penalised). No `services.fail2ban`, no CrowdSec *host* agent, no NUT/UPS config (grep: none).
- **Impact:** LAN brute-force surface on admin SSH, unpatched drift risk, rebuild surprises (firmware, firewall), and no graceful power-loss handling beyond filesystem journaling.
- **Remediation:** Set key-only SSH once keys are verified (`PasswordAuthentication = false`), add `system.autoUpgrade` with a flake lock policy (or documented manual cadence), enable redistributable firmware on worker, import control `node.nix` (or delete it), consider `services.fail2ban` or CrowdSec host agent, decide swap explicitly for k3s (`swapDevices = []` + verification).
- **Downtime:** NixOS rebuilds/reboots per node (control reboot = control-plane outage window; worker reboot = most apps down). Stage during maintenance.
- **Side effects:** Key-only SSH done wrong locks out admin access — verify key login from a second session first.

#### F-13 — Storage design: root export, no cache tuning, Delete-reclaim local-path
- **Severity:** MEDIUM (HIGH in combination with F-01/F-04)
- **Affected:** NFS CSI (`nfs-kubernetes`, `nfs-media`), `local-path` class
- **Evidence:**
  - `kubernetes/infrastructure/storage/nfs-csi/helmrelease.yaml`: `nfs-kubernetes` parameters `share: "/"` (server exports filesystem root — `docs/architecture.md:30` already flags: “broader than necessary. Replace with a dedicated, least-privilege export”). `nfs-media` adds `subDir: media`, `mountPermissions: 0775`.
  - No mount-option tuning for cross-node cache coherence (only `nfsvers=4.1`); F-04 is the demonstrated consequence on the media PV.
  - `local-path` SC: `Delete` reclaim + `WaitForFirstConsumer` (live SC list) — PVC deletion destroys the only copy of app DBs (see F-01). PV requests are fixed-size (5Gi ×7, Jellyfin 10Gi) with no quota alerts; worker VM disk already 78%.
  - Two PV objects serve the same share (`media-data-downloaders` static PV for `downloaders` ns + dynamic `media-data` for `media` ns) — works, but split-brain risk if edited independently.
- **Impact:** Over-broad export widens blast radius of any NFS/client compromise (server exports host root to both nodes); cache incoherence causes silent import failures; Delete reclaim turns accidents into data loss.
- **Remediation:** Narrow the export to a dedicated media root (planned in architecture.md:30), add `lookupcache=none`/`actimeo` tuning at next PV recreation, switch local-path to `Retain` (or document + protect via backups per F-01), unify the two media PVs at a maintenance window.
- **Downtime:** Export/PV changes need a media downtime window (all media pods remount/restart).
- **Side effects:** Narrowing the export requires updating SC + recreating PVs; `lookupcache=none` adds server load (trivial at this scale).

### LOW

#### F-14 — LAN plaintext + stale/orphan inventory
- **Severity:** LOW
- **Evidence:** All IngressRoutes use the `web` (HTTP :80) entrypoint; `websecure` exists but is unused (live route list) — LAN logins (Grafana/Jellyfin/arr) traverse the LAN in cleartext (mitigated somewhat by HSTS header on Jellyfin public route). Orphans found live: `default/nfs-test-pvc` + `nfs-test` pod (completed), 8× `node-debugger-*` pods in `default` (completed/error, from ad-hoc debug sessions), `media/nfs-inspect` (completed, 29h), retained Helm job pods. Homepage still links SearXNG via `*.homelab` and “Readarr” to the pre-migration bookshelf on CT101 (`192.168.0.34:8787`, group-6 pending by design). Traefik dashboard API enabled on the internal entrypoint (no route publishes it).
- **Impact:** LAN credential sniffing (needs LAN foothold), operational clutter masking real signals.
- **Remediation:** Adopt `websecure` + internal CA for `*.home.lab` if LAN trust is ever in doubt; delete orphan pods/PVC; prune stale Homepage links during group-6 migration.
- **Downtime:** None/minimal. **Side effects:** Internal CA adds cert distribution to clients.

#### F-15 — Operational loose ends in app config (in-PVC, not Git)
- **Severity:** LOW
- **Evidence:** Qbit has no persistent WebUI password (temporary per boot; Homepage/LAN access via subnet whitelist — verified working after whitelist extension to `10.42.0.0/16`); `.bak-hpfix*` backup files left on the Qbit config volume; Jellyfin Enhanced/SeerrFin plugins present with manual XML patch (F-11); FlareSolverr OOM history (1Gi→2Gi limit raised earlier; currently 0 restarts — residual risk on the 8 GiB worker VM under Chromium load).
- **Impact:** Minor security/consistency debt; Qbit password posture relies on whitelist scope.
- **Remediation:** Set a real Qbit password via the WebUI (GUI writes the hash correctly), store it in `homepage-secrets`, optionally drop the pod-subnet whitelist entry; delete `.bak-hpfix*` after confirming config health; keep FlareSolverr limit under review.
- **Downtime:** None. **Side effects:** Removing the whitelist before setting the password would lock out the widget — order matters.

### INFORMATIONAL

- **I-01 Secrets discipline in Git is good:** only SOPS/age ciphertext is committed (`alertmanager-secret`, `grafana-secret`, `pve-exporter-secret`, each verified `ENC[...]`-only values); examples are placeholders; a separate public-repo scan (HEAD + all branches + full history) found **no** plaintext credentials. Live-only secrets (`homepage-secrets`, `gluetun-vpn`, `crowdsec-bouncer`, `sops-age`, chart-generated LAPI creds) exist only in-cluster.
- **I-02 Media supply chain is better than the platform average:** arr suite, Seerr, Jellyfin, Tdarr, FlareSolverr, Qbit digest-pinned in manifests; Flux `prune: true`, SOPS decryption, and 10m reconciliation configured (`clusters/homelab/*.yaml`); Flux currently `True` at HEAD on all Kustomizations.
- **I-03 Current health is calm:** nodes Ready, no pressure conditions, only 1 benign Warning event (CoreDNS config forming), SMART `PASSED` on the media disk, clocks in sync (verified epoch equality host↔control), media disk 87% / worker root 78% are the watch items.
- **I-04 Group-6/migration leftovers are tracked, not hidden:** old Docker appdata on CT101 remains stopped as rollback; books/Soulseek automation migration is documented as future group 6 (`kubernetes/apps/media/group6/README.md`).

---

## 3. Security assessment (summary)

- **Internet surface** is admirably small: exactly one public hostname (Jellyfin via NPMplus → Traefik). Everything else is LAN/cluster-internal (verified via Services + IngressRoutes inventory; NodePorts are LAN-only). The weakness is that the public path’s components are unmanaged (F-03) and its WAF is detection-only (F-07).
- **Authentication:** app-level logins exist (Grafana admin password in a Secret, Jellyfin users, *arr API keys) but are reachable over plaintext HTTP on the LAN (F-14); Prometheus/Homepage have none (F-06).
- **Workload isolation** is the weakest layer: privileged apps + hostPath mounts + no NetworkPolicies/PSS + default SA tokens (F-05). A Jellyfin compromise should be assumed to reach worker-node root and, from there, every local-path database and the control node’s LAN services.
- **Secrets at rest:** strong in Git (SOPS), weaker in scope (live-only secrets have no backup/rotation story — F-11), and the age key is a single point of total secret compromise (custody unverified — §7).
- **Supply chain:** media stack digest-pinned; platform apps largely tag-pinned; one floating `:latest` remains (slskd) (F-10).

## 4. Backup & disaster recovery assessment

| Data | Location | Backup coverage (verified) |
|---|---|---|
| Media files (`/mnt/media` sdb1) | Single disk, 87% | Restic same-disk job (`restic-kubernetes-backup.timer`, last ran ~19h before audit) — protects vs accidental deletion only |
| NFS PVCs (`nfs-kubernetes`) | Same sdb1 disk | Included in Restic tree (`/mnt/media/kubernetes`) — same caveat |
| `local-path` PVCs (arr/seerr/jellyfin/tdarr/crowdsec DBs) | VM 123 local-lvm disk | **None found.** Excluded from PVE vzdump job; not in Restic tree |
| etcd + cluster Secrets (control) | Control node local disk | **None found** (no etcd snapshot job/CronJob in cluster; control is not a Proxmox guest in the job list) |
| CT101 rollback appdata | CT101 `/opt/appdata` | Manual rollback copies only (stopped containers) |
| Proxmox VMs/CTs (excl. 123) | PBS nightly job | Job exists; **target currently unreachable** (backups presumably failing since PBS went down) |

Restore capability: a same-disk Restic restore is claimed tested in `docs/architecture.md:42` (not re-verified here); no restore drill evidence for etcd, local-path DBs (SQLite consistency requires dump/quiesce, not file copy — WAL files were a recurring hazard during migration), or full-cluster rebuild. **Verdict: accidental-deletion recovery = plausible; disk/host/complete-cluster loss = unrecoverable today.**

## 5. GitOps & reproducibility assessment

- **Works well:** Flux (source/kustomize/helm/notification controllers) reconciles `apps` + `infrastructure` from `main`; SOPS decryption is wired (`clusters/homelab/apps.yaml:15-18`); substitution injects the CrowdSec bouncer key from a Secret with no credential in Git; Helm releases are pinned (CSI 4.13.6, CrowdSec chart 0.24.3/app v1.8.2) and report `Ready`.
- **Gaps:** (1) Platform layers outside Flux’s reach — Proxmox VM definition, NPMplus, AdGuard, router, DuckDNS — are manual (F-11). (2) K3s-owned objects (Traefik HelmChart/HelmChartConfig, CoreDNS custom CM) are Flux-managed by adoption; K3s addon templating can fight/overwrite them on upgrade/reboot and Flux must reconverge — drift flaps were observed during the CrowdSec rollout (several reconciliation retries). (3) Live-only Secrets and in-PVC config patches mean Git ≠ cluster for a handful of critical values (F-11/F-15). (4) No `Alert`/`Provider` resources — Flux failures are silent unless watched (F-09). (5) Two Flux `downloaders`/`media` PVs for one share (F-13) invites future edit mistakes.
- **Rollback:** Flux prune + Git history give clean app rollbacks for manifests; data rollbacks depend on F-01 fixes.

## 6. Prioritized remediation roadmap

**P0 — stop the bleeding (no/low downtime):**
1. Restore PBS reachability; add VM 123 to the vzdump job; verify a test restore of the worker VM (F-01).
2. Add etcd snapshots + SQLite dump backups for local-path DBs to an off-host target; run one restore drill (F-01).
3. Renew/verify the Jellyfin DuckDNS cert before **2026-12-18**; add a 14-day expiry alert (F-03, F-09).
4. Disk alerts (media ≥85%, worker root ≥85%) — both are already close (F-02/F-09).

**P1 — close the big holes (maintenance windows):**
5. Codify the public edge: repoint NPMplus → Traefik directly (retire `jf-fwd`), export NPMplus/AdGuard configs to Git (encrypted where needed), document router forwards (F-03, F-11).
6. Move Qbit password to a real GUI-set password + Secret, then drop the pod-subnet whitelist entry; delete `.bak-hpfix*` files (F-15).
7. NetworkPolicies (default-deny + explicit allows), dedicated SAs with automount off for app pods, PSS labels (`baseline` cluster-wide, `restricted` where viable) (F-05).
8. CoreDNS ×2 nodes; `*.home.lab` answered by both node IPs (F-08).
9. Freeze `slskd` by digest; digest-pin homepage/monitoring images on next bump (F-10).

**P2 — durability & operability:**
10. Narrow NFS export to a dedicated media root; retune mount cache options at the next PV recreation; unify media PVs (F-13, F-04).
11. Worker i915 firmware declaratively in NixOS; import control `node.nix`; key-only SSH; auto-upgrade policy; decide swap (F-12).
12. Monitoring depth: node/disk/cert/backup/Flux rules, second notification path or dead-man’s switch, Loki retention 30d (F-09).
13. WAF tuning soak → enable blocking by change window (F-07).
14. Write the missing runbooks (Flux bootstrap, secret re-provisioning, VM creation, backup/restore, cluster recovery) listed in `docs/runbooks/README.md:5-6` (F-11).

## 7. Explicitly not verified (evidence gaps)

- NPMplus internals (proxy hosts, ACME renewal mechanics/log), router port-forwards, DuckDNS updater, AdGuard config — hosts not administrable with available credentials (SSH denied on `.27`; `.42` not inventoried). Public-path behaviour was verified only from outside (TLS/HTTP responses).
- PBS internal state and reason for unreachability (host down vs network) — only ping/HTTPS failure verified from the hypervisor.
- Age private key custody, backup location, and rotation; SOPS decryption was not attempted (by design).
- Whether control-node NFS divergence (F-04) also affected `nfs-kubernetes` PVC writes (Prometheus/Grafana/Loki data on control) during the divergence window — needs a write-probe audit per PVC; not performed (read-only constraint + time).
- Physical layer: PSU/UPS, switch, cabling, actual disk model/age beyond SMART overall-health, Proxmox host OS patch level.
- Live swap usage on nodes, Grafana anonymous-auth runtime setting (config defaults suggest disabled; not probed), Traefik dashboard reachability from LAN (cluster-internal only by Service design; not port-scanned).
- Restore testing of any backup system (Restic claim in `architecture.md` taken at face value).
- Container image CVE scan (no registry/vuln data pulled; supply-chain findings are configuration-based).

---

*End of audit. Evidence was collected read-only on 2026-12-12 against Git HEAD `7329832` and the live cluster at that time; line numbers refer to that tree.*

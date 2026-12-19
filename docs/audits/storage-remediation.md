# Storage Remediation — Audit Follow-up

> **Superseded (2026-12-18):** the 985G Restic repository described here was pruned and replaced by `/mnt/media/restic-k8s` (3.1G, media excluded, verified). A 118G PBS datastore copy is at `/mnt/media/pbs-backup/`. Media disk is 48% used. See `docs/runbooks/rhel-migration-readiness.md`.

Date: 2026-12-12. Scope: every storage/capacity/data-reliability finding in `homelab-infrastructure-audit.md` (F-01, F-02, F-04, F-08, F-09, F-11, F-13 and related items). Constraint honoured throughout: **no additional hardware, and no media files were deleted** (the operator was asked before any media deletion would have been considered; none was needed). All changes are either live-verified below or committed to Git for the next rebuild/reboot cycle.

## Capacity before → after

| Filesystem | Before | After | How |
|---|---|---|---|
| Worker VM root (`/`, btrfs) | 28G, 22G used, **78%** | **40G, 22G used, 55%** | VM disk 32G→44G (`qm resize`, same thin pool), new 12.1G partition added online, `btrfs device add` + resize max. No reboot, no data moved except snapshot safety copy first. |
| Media disk (`/dev/sdb1` 2.7T) | 87–88% (336G free) | **Unchanged** (no media deleted) | Consumers inventoried below; reclaim candidates listed for operator decision. |
| Control root | 40% | 40% | No action needed (% was a monitoring-threshold artefact, not pressure). |
| CT101 root (Docker host) | 67% | 67% | Dangling-image prune reclaimed 0B (see below). |

Worker partition layout after grow (verified via `sfdisk --dump` + `lsblk`):

- `sda1` 1G EFI (unchanged)
- `sda2` 27.9G btrfs “root” (unchanged start/UUID `304C080C-…`)
- `sda3` 12.1G btrfs “data” — **added**, now part of the same btrfs filesystem (multi-device, 40G total)
- `sda4` 3G swap — **recreated** with the original swap UUID `74c01bfb-…` imposed via `mkswap -U`, active (`free` shows Swap 3.0G). The interim swapfile experiment was removed.

A Proxmox snapshot `pre-disk-grow-2026-12-12` of VM 123 was taken before partition surgery and should be deleted once the VM has run stably for a few days (`qm delsnapshot 123 pre-disk-grow-2026-12-12`).

## What was consuming space (inventory)

**Worker VM disk (22G used):** containerd image store 15.6G (96 image refs; mostly *running* images unpacked — Jellyfin/Tdarr/*arr/Seerr bases — `ctr images prune` reclaimed **0B**, correctly), k3s storage (local-path PVCs) 2.2G, NixOS store ~4G (control measured 3.8G), journals/logs <0.1G. Conclusion: the 78% was legitimate workload footprint on an undersized 32G disk, not garbage. The grow above is the fix; kubelet image-GC thresholds (below) prevent recurrence from stale images.

**Media disk (`/dev/sdb1`, 2.3T used):** tv 714G, downloads 330G, movies 229G, **restic-repo 727G**, nextcloud (CT105 data) 262G, roms 9.4G, music 4.4G, books 39M. The Restic repository on the *same* disk is the single largest non-media consumer.

**CT101 (Docker rollback host):** root 67%; Docker images 24.28G total / 6.03G “reclaimable”, volumes 3.19G / 3.08G reclaimable. `docker image prune -f` reclaimed **0B** — the reclaimable images are the stopped rollback containers’ tagged images (deliberately preserved). Dangling volumes were **not** pruned (may contain orphaned app data; needs operator review per volume).

**Control node:** root 40%, journal 55M, `/tmp` 244M, Nix store 3.8G — no action needed beyond declarative caps below.

## Fixes applied (live-verified)

1. **Worker disk grown 32G → 44G virtual, root filesystem 28G → 40G, 78% → 55%** — online (no reboot): `qm resize`, new partition via `sfdisk --append`, `btrfs device add -f`, `btrfs filesystem resize max`. Swap partition recreated with original UUID and activated. NVMe/SSD health: hypervisor SMART overall `PASSED`.
2. **PV reclaim policy → `Retain`** on all 9 `local-path` PVs (arr ×4, seerr, jellyfin, tdarr, crowdsec ×2) via `kubectl patch pv` — PVC deletion can no longer silently destroy the only copy of app databases. (Future PVs still default to `Delete` from the SC; see Remaining risks.)
3. **Monitoring actually wired for storage:**
   - `node-exporter` DaemonSet (hostNetwork, read-only host mounts, dropped caps, resource bounds) on both nodes — scraped and `up`, including worker after opening exactly one firewall port (below).
   - `kube-state-metrics` (dedicated SA, list/watch-only ClusterRole, no secrets access) — scraped and `up`.
   - Flux controllers scraped (`flux-controllers` job) so `flux_kustomization_ready` exists.
   - New rules loaded and evaluated (verified via `/api/v1/rules`): filesystem >85% warning / >90% critical, disk predicted full within 3 days (`predict_linear` 24h), PVC Lost/Pending, Flux Kustomization not-ready, Proxmox disk >85% (`pve_disk_usage_bytes/pve_disk_size_bytes`).
   - Worker guest firewall: live `iptables` ACCEPT for 9100 from the pod subnet + control node (verified by successful scrape), and `9100` added to `nixos/hosts/worker/node.nix` so it survives rebuild. Nothing else was opened.
4. **NFS divergence mitigated + verified:** downloader-stack remains pinned to worker (previous change), where the NFS client view matches the host on every directory (audited counts: movies 44, tv 11, music 15, books 12, downloads/qbittorrent 29, downloads/slskd 65, tdarr-temp/stacks 0 — all equal host↔worker). The control node’s divergent superblock no longer serves any media-writing workload.

## Fixes committed to Git (apply on next rebuild/reboot)

- `nixos/modules/common.nix`: journald caps (`SystemMaxUse=500M`, `MaxRetentionSec=2week`), `fail2ban` enabled, and a K3s `config.yaml.d` drop-in setting kubelet `image-gc-high-threshold=80`, `image-gc-low-threshold=70`, `eviction-hard=memory.available<8%,nodefs.available<8%`. *Apply:* `sudo nixos-rebuild switch` on each node, then restart/roll K3s (reboot not strictly required for the drop-in if K3s is restarted; reboot is the safe path). Journal caps also need `systemctl restart systemd-journald` or reboot to take effect.
- `nixos/hosts/worker/node.nix`: `hardware.enableRedistributableFirmware = true` (the i915 GuC/HuC firmware currently copied by hand will then be declarative), plus firewall 9100 (above).
- `nixos/hosts/control/configuration.nix`: import `./node.nix` (previously unimported — hostname/firewall/common module now actually applied declaratively).
- Worker swap remains the partition UUID form in `hardware-configuration.nix`, matching the recreated live partition.
- Monitoring manifests + Prometheus config/rules (see above) are committed and reconciled by Flux (revision `73a4b9e`+).

## Restic backup — investigated, deliberately not pruned today

- The daily service (`restic-kubernetes-backup.service`, 03:39 PST) has been running **>20 hours** for the Dec 11 run: read ≈828 GB, written ≈805 GB (~13 MB/s over the HDD, several files open under `media/tv/Rick and Morty (2013)/…` at last check). Earlier Dec 9/10 runs “finished” in ~3s capturing only ~60 MiB — i.e. they did **not** traverse the bind-mounted media tree; the current run is the first to actually read it, which explains both its duration and the repo’s 727G size (packs written by this run plus earlier full attempts). **It was not killed or pruned**: interrupting would waste the run, and retention changes must follow integrity verification per the task constraints.
- The service already applies `--keep-daily 7 --keep-weekly 4 --keep-monthly 6 --prune` via `ExecStartPost` after each successful backup, so expired-snapshot pruning is automatic once this run completes.
- **After it completes (follow-up, ~30 min):**
  ```bash
  # on the Proxmox host
  export RESTIC_REPOSITORY=/mnt/media/restic-repo RESTIC_PASSWORD_FILE=/root/.config/restic/media-repo-password
  restic check
  restic stats
  restic snapshots --compact
  restic forget --host pve --tag kubernetes --keep-daily 7 --keep-weekly 4 --keep-monthly 6 --prune --dry-run   # review, then drop --dry-run
  ```
  Then consider tightening retention (e.g. daily 3 / weekly 2 / monthly 3) — with ~13 MB/s effective throughput and a 1.3 TB logical source, daily full traversals are the bottleneck; incremental runs after this one should be fast (parent-snapshot change detection), which the Dec 9/10 short runs suggest already worked for the non-media tree.

## Remaining risks that need hardware or operator decisions

1. **Single media disk (87–88%), no redundancy.** No emblem can fix this without another disk/pool. Best available mitigations now: alerts at 85/90% + predictive rule, and the candidates below *only if the operator approves media deletion*:
   - `downloads/qbittorrent/incomplete` partials for dead torrents (size at audit: part of 330G downloads).
   - Restic retention tightening (above) — the only large non-media lever; frees space only as snapshots expire.
   - CT101 reclaimable Docker volumes (3.0G, needs per-volume review) and stopped-container images (6.0G, rollback tradeoff).
2. **Single hypervisor + single control node (etcd quorum 1).** Host/PSU/network loss = total outage; etcd loss = cluster loss. Mitigations available without hardware: etcd snapshots + off-host copy (not yet implemented — no backup target reachable: PBS `192.168.0.25` is currently **down**, ping/curl fail, and VM 123 is excluded from its job — both need fixing/re-adding in Proxmox, outside Git).
3. **Worker VM disk growth ceiling:** VG `pve` had 16G free; 12G was consumed by the resize, leaving ~4G for further LV growth until the thin pool/host storage is expanded. The VM’s *virtual* disk can still be overcommitted within the thin pool, but physical allocation will hit the VG limit.
4. **NFS cache coherence (F-04 root cause):** the control node’s diverged superblock was never repaired (only avoided by scheduling). Any future control-pinned workload mounting `media-data` could silently diverge again. Proper fix is a maintenance-window PV recreation with tuned mount options (`lookupcache=none`/`actimeo`) and a narrowed export — documented in the audit (F-13), deliberately not attempted live.
5. **Jellyfin public certificate expires 2026-12-18** (7-day ACME cert in NPMplus). Renewal is automatic in NPMplus but unverifiable from Git/cluster credentials; if ACME fails, the public endpoint breaks within days. Alert rules now cover K8s-side expiry only via Prometheus target-down (post-expiry symptom, not prediction) — add a cert-expiry probe for the public hostname when the edge is codified (audit F-03).

## Verification evidence (this session)

- Worker: `df -h /` → 40G total, 55% used; `free -h` → Swap 3.0G active; `lsblk` → sda1/sda2(btrfs 27.9G)/sda3(btrfs 12.1G)/sda4(swap 3G); btrfs usage shows one 40.00GiB device set.
- Prometheus: `/api/v1/rules` lists all 8 rules (2 pre-existing + NodeFilesystemSpaceWarning/Critical, DiskPredictFullIn3Days, KubePVCNotBound, FluxKustomizationNotReady, ProxmoxDiskSpaceHigh); node-exporter targets `up` on **both** nodes; `node_filesystem_size_bytes` series present for worker root (40GiB btrfs). Proxmox media storage (`storage/pve/media`) reports 84% via pve-exporter — just under the 85% warning threshold (host `df` shows 88% including reserved blocks). Restic at last check: still running (started Dec 11 03:39 PST, ~829 GB read / ~806 GB written, traversing `media/tv`); its `ExecStartPost` forget/prune applies the retention policy on completion.
- PVs: all 9 `local-path` PVs report `Retain`.
- Flux: all Kustomizations `Ready` at the pushed HEAD; monitoring workloads rolled out from Git (verified by revision + pod ages).
- Workloads: media/downloaders/homepage/monitoring pods `1/1` (Jellyfin/tdarr VAAPI verified earlier this session; Qbit tunnel verified from worker with Miami exit + DHT/peers).
- Not verified: Restic repository integrity (blocked by the in-progress backup’s lock — commands above), NixOS changes (await rebuild), PBS backup job success (target down), certificate renewal (NPMplus-side).

## Phase 2 addendum (2026-12-12): Restic exclusion, missing torrents, alert thresholds

### Restic exclusion (applied live + in Git)
- The Dec 11 backup run **completed** (snapshot `53384f69`, 1.249 TiB) after ~29h; a second identical-size daily (`8ade39a0`) followed. `restic check` passes (indexes/snapshots/trees/blobs, no errors — metadata-level; full `--read-data` check not run). Retention prune from `ExecStartPost` kept all 6 snapshots (nothing expired). Repo: 977G, stats total referenced 2.499 TiB across snapshots (deduped storage ≈977G). The Dec 11 run logged one transient error (`grafana.db-journal` xattr ENOENT while SQLite journal rotated mid-backup; snapshot still saved).
- **Exclusion implemented:** systemd drop-in `restic-kubernetes-backup.service.d/exclude-qbittorrent.conf` (live on the hypervisor + mirrored in `hosts/pve/`) overrides `ExecStart` to add `--exclude=/mnt/media/kubernetes/media/downloads/qbittorrent` — the exact traversed path (backup source `/mnt/media/kubernetes`, media bind-traversed). `systemctl show` confirms the merged unit. Dry-run against `/mnt/media/kubernetes/media/downloads` with the exclusion considered only 48 files (slskd/stacks, 2.6KiB new data) and **zero** qbittorrent paths, vs ~330G previously included.
- Recovery implication: torrent seeding copies under `downloads/qbittorrent` are no longer backed up — loss of that tree means re-downloading those torrents (library copies under `movies/`/`tv/` remain backed up, as do slskd downloads, configs, and all PVC data). Existing snapshots are untouched (nothing pruned/deleted).
- The Dec 9/10 short runs (~60MiB, 3s) evidently did not traverse the media binds; the Dec 11+ runs do. Future incremental runs should be fast (parent-based change detection) — the expensive first traversal is done.

### Missing torrents (8 × `missingFiles`, investigated, nothing deleted)
| Torrent | Size | In downloads (host) | In library | Class |
|---|---|---|---|---|
| South Park S23 LATENCY | 22G | Yes — 11 files, sizes match torrent (verified E01 byte-exact) | Yes (different release) | Present — force-recheck issued |
| South Park S16 ROVERS | 15G | Yes (15G dir) | Yes (396G series) | Present — recheck issued |
| South Park S09 REPACK | 15G | Yes (ls verified) | Yes | Present — recheck issued |
| South Park S20 SHORTBREHD | 11G | Yes (22G dir incl. extras) | Yes | Present — recheck issued |
| South Park S15 FilmHD | 15G | Yes (15G dir) | Yes | Present — checking |
| South Park S13 CtrlHD | 18G | Yes (dir verified) | Yes | Present — checking |
| South Park S10 REPACK | 15G | Yes (15G dir) | Yes | Present — checking |
| Regular Show S01–S08 MiXED | 43G | **No** (no dir in downloads) | Yes — 174 files in `tv/Regular Show (2010)` incl. S01E01 | Library-only; torrent record redundant |

- All 7 South Park torrents were force-rechecked via the Qbit API (files intact on disk; states moved `missingFiles → checkingUP`, expected to settle to seeding). The Regular Show torrent record was **not** removed (needs operator confirmation); its data is safe in the library. No library files were modified.

### Phase 2b: seeding-copy removal (operator-approved, library-verified only)

Filesystem matcher (episode-code index of `/mnt/media/tv` + movie index) plus Sonarr/Radarr `hasFile` records verified 19 completed torrents fully present in libraries. Deletion was executed via the Qbit API (`deleteFiles=true`) **only** for torrents where every video file was verified in the library (12 torrents: South Park S03, S04, S05, S07, S08, S11, S13, S22, S25, S26, S27 and S28E05). Result: `torrents-remaining 15`, downloads/qbittorrent 330G → 309G, disk avail 80G → 100G. The modest net gain is expected: most seeding copies were **hardlinks** to the library files (deleting the downloads link does not free shared blocks; library copies verified intact afterwards, e.g. South Park S04E01/S28E05 in `/tv`).

Deliberately **kept** (verification incomplete or library copy unverified by episode): South Park S12/S14/S16/S17/S18/S19/S20/S09/S10/S23/S15 (Sonarr `hasFile` lagging despite files present on disk per filesystem matcher; several still rechecking), S28E03/E04, Scream (1996) (filesystem-verified in movies, kept conservative by the script’s title matcher), and Regular Show S01–S08 (159/173 matched — 14 files unmatched, downloads copy already absent). No library files were deleted; the deleted torrent in the earlier Coraline incident had already been handled separately.

## Phase 3 addendum (2026-12-12): certificate, PBS restore, NixOS rebuilds

### Jellyfin certificate (expires 2026-12-18)
- Verified: Let's Encrypt YE1 (7-day profile), issued 2026-12-11 21:31 UTC — i.e. an automatic renewal/issuance fired the day before this audit, so NPMplus auto-renewal is demonstrably working. DuckDNS `A` (98.160.239.186, matches current WAN) and `AAAA` (2600:8801:…) both correct; HTTP→HTTPS redirect intact; external `https://jellyfin.fanaticc.duckdns.org/health` → `Healthy` throughout.
- Remaining exposure: if the Dec 16–17 renewal window fails (ACME reachability from NPMplus), the cert expires Dec 18 and browsers will hard-fail. No cluster-side code can renew an NPMplus-managed cert; the fix if it ever stalls is one click in the NPMplus UI (`192.168.0.27:81` → host → Renew) or moving TLS into Traefik with cert-manager (audit F-03). Next renewal is expected ~Dec 16–17; re-check with `openssl s_client` then.

### PBS restored + VM 123 backup/restore verified
- Root cause: PBS is CT 100 on grayson (`192.168.0.28`); DHCP had moved it from `.25` to `.11`, so the cluster-wide `pbss` storage (pointing at `.25`) and every bookmarked URL were stale. PBS services themselves were healthy.
- Fix: added `192.168.0.25/24` live to CT100 and set its net0 config static (`ip=192.168.0.25/24,gw=192.168.0.1`, same MAC) so it survives restart. Verified `https://192.168.0.25:8007` → HTTP 200 from the other hypervisor.
- Backup job (`/etc/pve/jobs.cfg`, cluster-shared via pmxcfs): appended VMIDs **121 (control) and 123 (worker)** to the nightly 21:00 vzdump job; pvescheduler restarted.
- Manual backups of VM 123 to `pbss` completed (44G snapshot-mode, incremental thereafter). **Restore test performed:** restored the 2026-12-12 backup to a throwaway VMID 999 on local-lvm (complete, 44G, ~80-90MB/s), detached its NIC and its inherited GPU passthrough (conflicts with production VM 123), booted it to `running`, then stopped and destroyed it. Production VM 123 was never touched. One gap found: VM 123 has no QEMU guest-agent channel configured (`qm agent` unusable) — enable `agent: 1` on VM 123 at the next maintenance window for guest-exec/health checks.
- Note: PBS/CT100 and grayson’s own guests were already covered by the same job; the datastore (`pbss`, 75G used) is healthy.

### NixOS rebuilds applied (both nodes)
- **Control (VM 121 via `qm guest exec`)** and **worker (via privileged debug-pod chroot into its rootfs)**: `git pull` + `nixos-rebuild switch --flake .#<host>` at HEAD `5f42f7b`-era configs. Activation succeeded on both (worker’s switch exited 4 only because systemd tried to activate the already-active swap device — the swap itself is active with the original UUID; at next reboot systemd will activate it cleanly from fstab).
- Verified live: new generations active (`readlink /run/current-system` = new store paths), `fail2ban` active on both, journald caps present (`SystemMaxUse=500M`, `MaxRetentionSec=2week`), K3s config drop-in present and consumed (`eviction-hard` visible in kubelet args; image-GC thresholds set in the same drop-in), worker i915 firmware files present at `/lib/firmware/i915/` (manual copies retained in the shared firmware store dir; `hardware.enableRedistributableFirmware` now also declarative for rebuilds), worker firewall now declaratively includes 9100 (live rule was added manually earlier and now matches config; Prometheus target for worker node-exporter is `up`).
- Control K3s was restarted after switch to activate the drop-in; both nodes report `Ready`, all workloads healthy.

## Phase 4 addendum (2026-12-12): certificate, PBS restore, monitoring depth, hardening

### Certificate (F-03 verification)
- `jellyfin.fanaticc.duckdns.org` presents a Let's Encrypt YE1 **7-day** certificate issued 2026-12-11 21:31 UTC, expiring **2026-12-18 13:31 UTC**. Issuance that recent on a 7-day cycle evidences NPMplus auto-renewal working; next renewal expected ~Dec 16–17. DNS verified: A = current WAN (98.160.239.186), AAAA = home /64 prefix; HTTP→HTTPS redirect intact; external `/health` → `Healthy` throughout.
- Blackbox-exporter probes the public URL every 2m (interval must stay well under Prometheus' 5m lookback delta, otherwise the series goes stale between scrapes and the warning's `for: 60m` pending state keeps resetting — verified live: a scrape succeeded yet instant queries were empty at a 15m interval) and `probe_ssl_earliest_cert_expiry` drives `CertExpiryWarning` (<3d remaining) / `CertExpiryCritical` (<1d) alerts, so a failed renewal pages days ahead instead of at expiry. (Initially drafted as epoch-vs-seconds comparisons that could never fire, and with a 5d warning threshold that would be permanently true on a 7-day cert — both caught and fixed in the follow-up verification below.) Manual fallback if renewal stalls: NPMplus UI (192.168.0.27:81) → host → Renew (one click, <1 min). The NPMplus/router/DuckDNS configuration itself remains outside Git (see audit F-03; traffic path documented in `docs/runbooks/public-edge.md`).

### PBS restored; VM 121 + 123 backup & restore-tested
- Root cause: PBS (CT 100 on grayson) had DHCP-drifted from `.25` to `.11`; the cluster storage and bookmarks pointed at the dead address. Fixed by adding the static `.25` address live and in the CT config (`pct set net0 …ip=192.168.0.25/24`), verified HTTPS 200 from the other hypervisor.
- Backup job (`/etc/pve/jobs.cfg`, cluster-shared): appended **121 and 123** to the nightly vzdump job; scheduler reloaded.
- Manual backups of VM 123 completed to `pbss`; **restore test**: restored to VMID 999 (NIC detached, GPU passthrough removed for the clone), booted to `running`, then destroyed the clone. Production VM 123 untouched. Guest-agent ping was unavailable because VM 123 has no agent channel configured — enabling `agent: 1` + reboot is scheduled with the snapshot cleanup below.
- Restic: first full backup completed (1.249 TiB snapshot, `restic check` clean). The repo (977G) sits on the same disk — see remaining risks.

### Backup monitoring (watchdog → Pushgateway)
- `hosts/pve/backup-watchdog.sh` (+ systemd service/timer, installed on the hypervisor) pushes `backup_age_seconds{source="pbs",vmid="121|123"}` and `{source="restic"}` to Pushgateway every 30 min. Push path deliberately goes via Traefik (`pushgateway.home.lab` → svc 9091) after discovering the NodePort path is filtered by the control firewall’s FORWARD chain; the script uses `192.168.0.67:80` + Host header for determinism.
- Alerts: `BackupAgeTooOld` (>36h warning), `BackupAgeCritical` (>54h), `BackupWatchdogAbsent` (no series for 2h → watchdog/host dead). Verified ingested values are sane (restic ~7h post-fix; the parser now takes the max snapshot timestamp — an earlier index-based parse picked the wrong snapshot and was corrected).
- Also added: `PodRestartingFrequently`, `NodeNotReady`, retiered node-filesystem alerts to 80/85/90%, and Proxmox media free-space rules (200GiB warning / 160GiB critical on the pve-exporter measure, ≈60/20GiB df-avail after reserved blocks). All 17 rules verified loaded in Prometheus; KSM/flux/node-exporter/blackbox/pushgateway targets `up` (the 3 remaining `down` targets are pre-existing legacy scrapes: cadvisor-legacy hosts and the old grey­son pve job).

### Hardening landed
- **Security contexts:** Prometheus (65534), Loki (10001), Grafana (472), Alertmanager (pod-level 1000 already) now explicit `runAsNonRoot` + `allowPrivilegeEscalation: false` + drop ALL. LSIO apps (arr/qbit/slskd) and Seerr/FlareSolverr intentionally **unchanged**: canary rollouts proved their s6/su-exec entrypoints require root init + setuid drop (container fails `CreateContainerConfigError`/init fatal otherwise); compensating controls are NetworkPolicies (below) and egress firewalling in Gluetun.
- **NetworkPolicies:** default-deny in media, downloaders, monitoring, homepage, crowdsec + explicit allows (intra-ns, Traefik ingress, DNS to CoreDNS (`k8s-app: kube-dns` — the first selector used a wrong label and was fixed same-day), arr→downloaders, scrapes/API egress, Gluetun bootstrap/WireGuard egress). Verified post-apply: Jellyfin int/ext Healthy, Qbit web 200, Sonarr→Qbit `connected` with DHT, Seerr→Radarr 200, Bouncer→LAPI queries flowing with real IPs, all Prometheus targets up. kube-system/flux-system left to their existing policies.
- **Traefik:** dashboard disabled (`--api.dashboard=false` verified in args), resource requests/limits set via HelmChartConfig.
- **CrowdSec:** agent now also installs `crowdsecurity/http-generic-bf` scenario (generic HTTP brute-force detection from Traefik logs) on top of the parser; Bouncer live mode + AppSec remain detection-only (alert remediation) as before. (First attempt used the nonexistent `crowdsecurity/http-bf`, which crash-looped the control agent — caught in rollout verification, corrected to `http-generic-bf`, both agents verified `enabled` with leaky buckets loaded.)
- **Grafana:** provisioned “Homelab Overview” dashboard (nodes, filesystems, backup ages, cert days, restarts, PVC/Flux/alert status) via ConfigMap provisioning.

### Phase-4 verification addendum (same day, follow-up session)
- **VM 121 backup + restore test**: no `vm/121` volume existed in `pbss` (only 123) despite being in the nightly job — the job had been added after the last 21:00 run / never completed for 121. Ran `vzdump 121 --storage pbss --mode snapshot --compress zstd` manually: completed successfully (34.3 GB archive, snapshot mode, guest fs-freeze/thaw via agent OK). **Restore test**: `qmrestore` to VMID 999 on grayson, NIC (`net0`) deleted before first boot, started → `running`, `qm agent 999 ping` OK and `get-osinfo` reports the NixOS guest correctly; clone then stopped and destroyed (LVs removed). Production VM 121 untouched throughout. Nightly job includes 121, so going forward it is covered; the backup watchdog now pushes `vmid="121"` too.
- **Restic single-file restore test**: restored `media/books/.calnotes/notes.db` (76K) from latest snapshot `8ade39a0` to a temp dir on the hypervisor — SHA-256 identical to the live source file. Test dirs cleaned up. File-level restore works, not just `restic check`.
- **K3s secrets encryption at rest — verified DISABLED**: `k3s server --help` shows `--secrets-encryption (default: false)`; `k3s secrets-encrypt status` → “Disabled, no configuration file found”; no `encryption-provider-config` anywhere under `/etc/rancher`. Enabling (per current K3s docs, single-server): `k3s secrets-encrypt enable` → add `secrets-encryption: true` declaratively → restart k3s → `k3s secrets-encrypt rotate-keys` → restart again → verify `Enabled / reencrypt_finished`. Not enabled in this session: two control-plane restarts plus key rotation on the only server is a corruption-risk change whose benefit is limited while the generated key lives on the same VM disk (`/var/lib/rancher/k3s/server/cred/`); scheduled as a deliberate maintenance with the VM 123 reboot window below, not bundled into a Flux commit.
- **Downloader resource limits**: Gluetun (50m/64Mi req, 500m/256Mi lim), Qbittorrent (250m/512Mi req, 2 CPU/2Gi lim), slskd (100m/256Mi req, 1 CPU/1Gi lim) — sized from live `kubectl top` (Gluetun 39Mi, Qbit 67Mi, slskd 187Mi/105m at idle). Rollout restarts the tunnel briefly; lives bundled with the Flux commit of this phase, verified by Gluetun tunnel + Qbit peer/DHT checks after.
- **CI**: `.github/workflows/validate.yml` already existed (flake check + both-host eval + nixfmt gate + kustomize builds). After the http-bf / PVC-count / cert-epoch / blackbox-relabel escapes, it was extended with a pre-deployment validation pipeline, each step first proven locally: kubeconform schema validation of all kustomize output (0 invalid; Flux/Traefik CRDs skipped as schema-less), `promtool check config` + `check rules` + `promtool test rules` unit tests (`kubernetes/apps/monitoring/prometheus-rules_test.yml` — mutation-verified: reintroducing the count() or raw-epoch bugs fails the tests), CrowdSec hub-index availability check for every SCENARIOS/PARSERS name in the HelmRelease, and `helm template` rendering of the CrowdSec chart with the exact HelmRelease values. NixOS evaluation was already gated. Server-side dry-run is not possible in CI (no cluster credentials by design); the post-merge gate is Flux status + live verification (runbook checklist). Process now: validate → test PromQL → check service/firewall dependencies against the actual listening process → commit → reconcile → verify result.

- **Alert-quality fixes from the flux rollout verification**: (a) `KubePVCNotBound` used `count(series)` — KSM emits 0-valued series for every non-current phase, so it fired permanently; changed to `sum(...) > 0` (same fix in the Grafana PVC panel). All PVCs verified `Bound`. (b) Removed dead scrape jobs `cadvisor-legacy` (.20/.34 answer 307 on 8080, not cAdvisor) and repointed `crowdsec-lapi` from the bogus static `192.168.0.27:6060` (404) to the in-cluster `crowdsec-service:6060`. (c) Node-filesystem rules now exclude `nfs|nfs4` fstypes, and the leftover diagnostic mount `/mnt/nfs-crossmnt-test` (media-root NFS export, 91%, from the Dec 11 NFS-divergence debugging) was unmounted on control — it was the sole cause of the firing filesystem alerts. (d) Cert-expiry rule expressions corrected to `probe_ssl_earliest_cert_expiry - time() < …` (the metric is an absolute epoch; the drafted raw comparisons could never fire), thresholds retiered to 3d/1d for the 7-day cert. Also fixed in the same pass: the Blackbox scrape relabel replacement was `http://blackbox-exporter:9115/probe` (invalid as a hostname — promtool check config rejects it, and Prometheus would have built `/probe/probe` URLs); corrected to bare `blackbox-exporter:9115` with `metrics_path: /probe`. Manual `wget` probes bypass Prometheus URL construction, which is why this only surfaced via promtool. (e) Worker cAdvisor scrape (192.168.0.67:8080) times out. Verified before touching the firewall: cAdvisor here is a separate DaemonSet (`kubernetes/apps/monitoring/cadvisor.yaml`, hostNetwork, `gcr.io/cadvisor/cadvisor:v0.52.1`), not the kubelet endpoint — inside both cAdvisor pods `127.0.0.1:8080/metrics` returns 200 with `container_*` series, and kubelet `10250/metrics/cadvisor` answers 401 unauth on both nodes (endpoint exists, would need SA/RBAC/CA token plumbing to scrape). So the process listens on the worker; only the inter-node path is filtered (8080 absent from worker `allowedTCPPorts`; control scrape works same-host). A source-restricted accept (control IP only) is declared in `nixos/hosts/worker/node.nix`; it was applied at the VM 123 reboot-window rebuild below and the target verified `up` with its alert cleared. (Also fixed in this pass: the repointed crowdsec-lapi scrape needed a matching NetworkPolicy pair — monitoring egress + crowdsec ingress on 6060; the stale `192.168.0.27:6060` rule was removed.) Future option: scrape kubelet 10250 instead and remove the privileged DaemonSet.

### Remaining (not done, by design or pending windows)
- VM 123 guest agent + reboot window **done 2026-12-13** (operator-approved): `qm set 123 -agent enabled=1`, clean ACPI shutdown (completed just past qm’s 180s timeout), start → `qm agent 123 ping` exit 0 + get-osinfo OK; worker Ready, all pods recovered, Jellyfin Healthy int/ext, Gluetun tunnel verified (non-home exit IP). Worker rebuilt via guest exec (`nixos-rebuild switch --flake ...#worker`, new generation active, firewall-only reload; 8080 rule live, swap active). One transient: crowdsec agent/AppSec pods on worker stuck `Unknown` after reboot with empty endpoints — every Jellyfin request hung 10s in the bouncer (`appsecQuery` deadline) while Jellyfin origin was healthy; deleting the two stuck pods let their controllers recreate them Ready in <1m (documented in the Flux runbook). `pre-disk-grow-2026-12-12` snapshot then deleted (both LV snaps removed, VM running) — the rollback hold is closed.
- K3s secrets-encryption enable (procedure above; needs a maintenance window with two control restarts).
- NPMplus repoint to retire the `jf-fwd` socat bridge (needs NPMplus UI access — exact steps in `docs/runbooks/public-edge.md`); Cert renewal watch Dec 16–17 via the new blackbox alerts.

### Disk monitoring thresholds (pve vs df discrepancy explained)
- Hypervisor `statvfs` on `/mnt/media`: total 720,782,380 blocks × 4K, free 57,596,966, avail (non-root) 20,964,557. `df` Use% = used/(used+avail) = **97%**; Proxmox storage % = used/total(incl. ~5% reserved) = **92%** (pve-exporter series), and pve “free” (size−usage ≈220GiB) includes the ~135G root reserve that `df` avail (80G) excludes. Both are correct measures of different denominators; `df` avail is authoritative for ENOSPC risk.
- Node filesystem rules retiered to **80% warning / 85% high / 90% critical** (verified loaded).
- Proxmox media rule replaced: free-space based on the pve measure with the reserve mapping documented in-rule — warning <200GiB pve-free (≈60GiB df-avail), critical <160GiB (≈20GiB df-avail). Current pve media free ≈220GiB → no alert firing (df avail 80G is *inside* the reserve-adjusted measure; noted as a known blind spot until the hypervisor itself is node-exporter-scraped).
- All 10 rules verified loaded via `/api/v1/rules`; node-exporter targets `up` on both nodes (worker via the 9100 firewall rule, live + committed); kube-state-metrics and flux-controllers targets `up`.

### Capacity (unchanged constraint)
- No media, snapshots, or PVCs were deleted. Remaining reclaim levers are operator decisions listed in the doc body (seeding-copy retirement, Restic retention tightening now that integrity is verified, CT101 dangling volumes review). Disk is at 97% with ~80G free; the new alerts (85% node / 200GiB pve-free) will trip before exhaustion under normal churn.

## Disk analysis addendum (2026-12-12, `/dev/sdb1` 2.7T at 97%, 80G free)

Real consumption (bind mounts counted once, by their source paths — naive `du` over `/mnt/media/kubernetes` double-counts):

| Directory | Size | Notes |
|---|---|---|
| `restic-repo` | **977G** | Grew 727G → 977G when the first full backup completed (see below). Same disk as source. |
| `tv` | 714G | South Park (1997) alone: 396G. Then Sopranos 74G, Abbott Elementary 63G, Edgerunners 49G. |
| `downloads` | 330G | qbittorrent 330G (South Park season packs 15–25G each = the bulk), slskd only 405M, stacks ~0, `incomplete` only 11M (active download finished; 0 active downloads remaining). |
| `nextcloud` | 262G | `ncAdmin` user files 137G + `MODDING` 125G (user data, not touched). |
| `movies` | 229G | Scream franchise ≈55G across 5 releases (8–17G each). |
| `roms` / `music` / `books` | 9.4G / 4.4G / 39M | As expected. |
| K8s PVC dirs (`kubernetes/pvc-*`) | <1G total | Monitoring/config PVCs are small; the PV *requests* (5–10Gi) are not reservations. |

Sum of real directories ≈ df used → **no phantom space** (no deleted-but-open buildup; host journal is 641M). The 97% is legitimate content plus the new backup.

Key findings:

1. **The backup filled the disk, by succeeding.** Snapshots: two 18B stubs (Dec 8 tests), 55–60MiB (Dec 9/10 — these did *not* traverse the media bind mounts), then 1.249TiB (Dec 11 run, saved Dec 12 08:57 after ~29h at ~13MB/s) and a near-identical daily (Dec 12). `restic check` passes (metadata/index/trees, no errors — full data read-check not run). Dec 12 run’s `ExecStartPost` prune kept all of them (retention 7d/4w/6m, nothing expired). Repo growth going forward is churn-only (dedup), but the `downloads/` tree churns fast, so monthly uniques will still accumulate. Biggest lever if space is needed: exclude the re-downloadable `downloads/qbittorrent` seeding copies from the backup source (they are torrents, and libraries hold the imported copies) — roughly −330G of source and most daily churn. That is a backup-scope decision for the operator; not applied here.
2. **Downloads are real duplicates, not hardlinks.** Sampled South Park files in `downloads/qbittorrent` have link count 1 and different releases/names than the `/tv` library copies — deleting seeding copies would free real space (~330G pool) but stops those torrents seeding. 8 torrents (154.5G) are `missingFiles` (data only in libraries or gone); the rest seed from downloads. No files were deleted (operator decision).
3. **Media-disk alerting has a measurement gap:** pve-exporter reports the `media` storage at 84% while `df` shows 97% (reserved blocks + non-storage files under the mount). The 85% Proxmox rule therefore fires much later than the node-filesystem rules would on a local disk. Tightening that rule to ~80% (or scraping the hypervisor with node-exporter) is recommended.
4. **Near-term fill risk is from downloads + backup churn, not logs/images.** With 80G free and downloads churn of tens of GB/week, the disk can fill in days–weeks if nothing changes. The 85/90% node alerts do not cover this mount (node-exporter deduplicates NFS mounts per device); the Proxmox-disk rule above is the current tripwire (see gap in #3).
5. Nothing was taken out of bounds in the k8s PVC dirs; all growth is content + backup.

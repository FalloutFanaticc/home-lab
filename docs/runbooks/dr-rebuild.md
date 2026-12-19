# Disaster recovery: rebuilding VMs and the cluster from Git

> **Current state (2026-12-18):** Restic repo is `/mnt/media/restic-k8s` (not `restic-repo`); DNS on `.42` is pihole (not AdGuard); cluster is three servers with embedded etcd, not two nodes. Node rebuild target is now RHEL 9 per `docs/runbooks/rhel-node-migration-plan.md`.

Companion runbooks: `pbs-recovery.md` (backup systems), `flux-bootstrap-recovery.md` (Flux itself), `public-edge.md` (public traffic). Automation: `scripts/bootstrap-flux.sh`, `scripts/verify-cluster.sh`, `scripts/restore-restic.sh`, plus the hypervisor timers in `hosts/pve/`.

**Tested vs documented.** PBS restore-to-boot is *tested* (VM 121 and 123, 2026-12-12/13: restore → boot → guest-agent ping → destroy clone). Fresh VM creation from a NixOS build is *tested end-to-end twice* (VM 998 drill and VM 124 server3, 2026-12-13: ISO + `nixos-install` → boot → cluster join). Flux bootstrap is scripted and dry-run tested; the script was not run against a from-scratch cluster.

## HA topology (since 2026-12-13) — embedded etcd, 3 servers

| K3s node | VM | Proxmox host | Node IP | Role |
|---|---|---|---|---|
| control | 121 | grayson (.28) | 192.168.0.66 | server, etcd member (first server) |
| worker | 123 | pve (.35) | 192.168.0.67 | server, etcd member (ex-agent) |
| server3 | 124 | steamdeck (.74) | 192.168.0.68 (static) | server, etcd member (fresh-built) |

- **Datastore conversion (done 2026-12-13):** control was converted SQLite → embedded etcd with the supported procedure (`services.k3s.clusterInit = true` + rebuild/restart; `state.db.migrated` marker). Pre-conversion backups taken first: fresh PBS vzdumps of 121+123 and a cold tar of control's `db/` + server token + `cred/encryption-config.json` relayed to grayson `/root/k3s-pre-etcd-backup-20261213-1730/` (sha256-verified). server3 joined second, worker converted agent→server last. `secrets-encryption` (AES-CBC, `reencrypt_finished`) and `tls-san` (all three IPs/hostnames) live in `nixos/modules/common.nix` so all members match; the encryption key syncs to joining servers automatically.
- **Backups:** PBS nightly job now covers VM 124 as well (all three VMs); `backup-watchdog` pushes `backup_age_seconds{vmid="124"}`. K3s scheduled etcd snapshots run every 12h (retention 5) per member under `/var/lib/rancher/k3s/server/db/snapshots/`; on-demand: `k3s etcd-snapshot save` in any server guest. **Restore warning (K3s docs): the snapshot is only usable with the same server token** (`/var/lib/rancher/k3s/server/token`) — PBS disk restore remains the preferred full-node recovery because it carries token + encryption config + snapshots together. Etcd-snapshot restore (`k3s etcd-snapshot restore`) is for total-cluster loss when PBS is unavailable.
- **Failure behaviour (verified 2026-12-13):** stopping k3s on server3 → node NotReady at ~50s, API on control/worker unaffected, Flux stays True; restart rejoins cleanly. Quorum is 2/3.
- **server3 fresh-build specifics (differences from the VM 998 drill):** custom minimal ISO built from the repo's nixpkgs with SSH pubkey (unsigned → VM EFI disk uses `pre-enrolled-keys=0`; Secure Boot off only matters for this VM), install via SSH-driven `nixos-install`, real hardware config from in-guest `nixos-generate-config` (by-UUID; the by-label stub fails in initrd — do not reuse labels), static `192.168.0.68` in NixOS, DNS must be `192.168.0.42` + `1.1.1.1` (router .1 doesn't answer DNS for this host), `.68` added to pve NFS exports before first boot, token relayed guest-to-guest via ephemeral keypair (never printed). VM shape: 2 sockets × 2 cores, 4096 MiB (`balloon: 4096` = no shrink), 32G virtio-scsi, q35 + OVMF, `onboot=1`.

## Scenario A — one VM lost, hypervisors + PBS healthy (preferred path)

Fastest and safest: restore from PBS (preserves disks, tokens, cluster state, secrets exactly).

```bash
# VM 123 (worker) lives on pve (192.168.0.35); VM 121 (control) on grayson (192.168.0.28);
# VM 124 (server3) on steamdeck (192.168.0.74). With 3 etcd members, losing one VM
# does not lose quorum — restore it at leisure; losing two requires PBS/snapshot restore.
pvesm list pbss | grep vm/123/            # pick latest
qmrestore pbss:backup/vm/123/<latest> 123 --storage local-lvm
qm start 123
qm agent 123 ping                        # guest agent channel (enabled=1)
```

Then: worker rejoins K3s automatically (token on disk), `scripts/verify-cluster.sh`.

## Scenario B — fresh VM from NixOS flake (PBS unavailable / new hypervisor)

Build the VM disk image from this repo on a Nix-capable host:

```bash
git clone https://github.com/FalloutFanaticc/home-lab && cd home-lab
nix build .#nixosConfigurations.worker.config.system.build.vm   # worker; use .control for VM 121
ls -l result/   # qcow2 disk image + run script (verify the .qcow2 filename)
```

Create the VM on the target hypervisor with the production shape (values from the live configs, 2026-12-13):

| Setting | VM 121 control (grayson) | VM 123 worker (pve) | VM 124 server3 (steamdeck) |
|---|---|---|---|
| cores / sockets | 2 / 2 | 2 / 2 | 2 / 2 |
| memory | 8080 | 8080 | 4096 (`balloon: 4096`) |
| machine / bios | (pc/i440fx default is fine; live VM uses ovmf) | `machine: q35`, `bios: ovmf` | `machine: q35`, `bios: ovmf` |
| cpu | `x86-64-v2-AES` | `x86-64-v2-AES` | `x86-64-v2-AES` |
| disk | 32G virtio-scsi (`scsi0`, iothread=1) | 44G virtio-scsi (`scsi0`, iothread=1) | 32G virtio-scsi (`scsi0`, iothread=1) |
| efi | `efidisk0` 4M ms-cert2023 pre-enrolled | same | `efidisk0` 4M `pre-enrolled-keys=0` (custom ISO is unsigned; Secure Boot off for this VM) |
| nic | virtio, vmbr0, firewall=1, **keep the original MAC** | virtio, vmbr0, firewall=1, keep original MAC | virtio, vmbr0, firewall=1 (MAC BC:24:11:40:50:DE), static .68 in NixOS |
| agent | `agent: enabled=1` | `agent: enabled=1` | `agent: enabled=1` |
| passthrough | — | `hostpci0: 0000:00:02.0,pcie=1` (Intel iGPU, VAAPI) | — |

```bash
qm create 123 --name nix-apps-k8s --cores 2 --sockets 2 --memory 8080 --cpu x86-64-v2-AES \
  --bios ovmf --machine q35 --scsihw virtio-scsi-single --agent enabled=1 \
  --net0 virtio=BC:24:11:57:10:D5,bridge=vmbr0,firewall=1 --ostype l26
qm importdisk 123 <result.qcow2> local-lvm
qm set 123 -efidisk0 local-lvm:vm-123-disk-0,efitype=4m,ms-cert=2023,pre-enrolled-keys=1,size=4M
qm set 123 -scsi0 local-lvm:vm-123-disk-1,iothread=1
qm set 123 -hostpci0 0000:00:02.0,pcie=1
qm start 123
```

Network/IP prerequisites (outside NixOS config): control must come up as `192.168.0.66` (worker’s `serverAddr` is hardcoded to it) and worker as `.67` (`nodeIP` in `nixos/hosts/worker/node.nix`). That addressing currently comes from DHCP reservations on the router — recreate them if the router also died, or set static IPs in the NixOS hosts before building.

**Worker join token (the one manual secret step):** `/etc/rancher/k3s/token` is root-only and never in Git. Copy it from the surviving control node via guest agent:

```bash
# on grayson (control is VM 121 there):
qm guest exec 121 -- cat /var/lib/rancher/k3s/server/node-token
# write it into the fresh worker (agent must answer first):
qm guest exec 123 -- /bin/sh -c 'install -d -m700 /etc/rancher/k3s && cat > /etc/rancher/k3s/token && chmod 600 /etc/rancher/k3s/token && systemctl restart k3s'
```

A fresh control with no cluster state is *a new cluster*: continue with Scenario C steps 3–5 (bootstrap Flux, restore data). Secrets then come from Git/SOPS + `scripts/bootstrap-flux.sh`, not from the old etcd-equivalent (sqlite on the lost disk).

## Scenario C — grayson (or everything) lost

Order matters; do not parallelize blindly:

1. **Hypervisor + media disk first.** Rebuild Proxmox, reattach `/dev/sdb1` at `/mnt/media`, restore NFS exports + bind mounts (see `pbs-recovery.md`). PBS (CT 100) itself is *not* in any backup — if grayson died with it, PBS history is gone; fall back to Restic + Git rebuilds below.
2. **VMs next.** Preferred: PBS restores if a PBS replica/copy survived. Else fresh NixOS builds per Scenario B (control first).
3. **Flux bootstrap:** `scripts/bootstrap-flux.sh --age-key <offline age key file>` (applies gotk, installs `sops-age`, creates the CrowdSec bouncer key, waits for reconcile). Also recreate the out-of-band `duckdns-token` Secret in `kube-system` (DuckDNS account token) or Traefik ACME renewal stays broken: `kubectl -n kube-system create secret generic duckdns-token --from-literal=token=<token> …` then restart Traefik.
4. **PVC/application data:** `scripts/restore-restic.sh latest /restore-target` on the host holding `/mnt/media/restic-repo`, then copy the restored tree into place deliberately and reconcile. (Restic repo password file lives at `/root/.config/restic/media-repo-password` on pve — keep an offline copy in a password manager; without it this step is impossible.)
5. **Edge:** router forwards/DuckDNS/AdGuard per `public-edge.md`; NPMplus is retired, Traefik ACME reissues automatically once DNS-01 works.
6. **Verify:** `scripts/verify-cluster.sh` must exit 0. Then run a **restore drill** (`hosts/pve/backup-drill.sh`) within a week to prove the rebuilt setup is itself backed up correctly.

## Simulation results (2026-12-13)

- **Worker-loss simulation (full):** restored VM 123 backup → VMID 999, joined cluster as `worker-drill` (`.68`, cordoned/tainted against prod workloads), NFS PV read via test pod (required temporary `.68/.70` NFS export allowances — real recovery reuses `.67`, already allowed), local-path PV dirs verified on restored disk, networking/API verified. Restore→Ready ≈ 6 min clean path (10m51s wall-clock including a drill-only node-IP clash fix). Clone destroyed, drill node object deleted, exports restored byte-identical.
- **Control-loss simulation:** restored VM 121 (post-encryption backup) → 999 on an isolated bridge (`vmbr9`, static `10.99.0.10` + on-link default route — K3s server *fatals with no default route*, so a NIC-less clone never starts the API). Local API healthy, 33 Secrets readable, encryption `Enabled/reencrypt_finished` with on-disk key, Flux state intact. Restore→API ≈ 8–9 min clean path.
- **⚠️ Host OOM incident during control sim:** grayson has only 11Gi RAM; running the 8GiB clone next to prod VM 121 triggered the host OOM killer, which killed **production VM 121** (recovered by `qm start 121`; sqlite/cluster damage: none observed, Flux True after). `backup-drill.sh` now caps clone RAM to host-available minus 1GiB and refuses below 2GiB. Never run an 8GiB clone on grayson alongside prod; pve (.35) is similarly tight (11Gi).
- **App-level recovery (Jellyfin):** from the worker drill clone, ran the restored Jellyfin config (hostPath PV dir + NFS media) as a static pod in-guest: `Healthy`, ServerId identical to prod (`f3fb4eba…`), wizard completed. Static pod + mount removed after proof.
- **Fresh-build test: PASS (2026-12-13).** Built VM 998 (pve, 4 GiB, no balloon) from the NixOS ISO + `nixos-install` using only this Git repo (partitioning mirror prod hardware-config: ESP + swap + btrfs @/@home/@nix; generated hardware-configuration injected). Boot → fresh single-node K3s Ready in ~1 min. Flux bootstrap (vendored gotk + SOPS age key from operator-placed file, contents never printed) reconciled infrastructure + apps at HEAD. Jellyfin config restored from a PBS-backup extraction (selective tar of the config PV from a disposable clone, transferred via hypervisor relay) → `Healthy`, ServerId identical to prod, wizard-completed. Clean-path timing ≈ 15–20 min boot→verified app (excluding image build/download). **nixos-generators images hang pre-console on this QEMU/PVE combination** (across GRUB/systemd-boot, scsi/virtio-blk, q35/i440fx, CPU models, 4/8 GiB — kernel loads then HLTs with no console output; prod initrd is 27MB classic vs generators ~140MB UKI): do not use generators for rebuilds here; ISO + nixos-install is the proven path.
  Manual steps the test exposed (all must be in the procedure): (1) operator places SOPS age key file; bootstrap creates `sops-age` with key name **`age.agekey`** (any other name silently fails decryption); (2) temporarily add the fresh/restored node IP to NFS exports on pve (recovery reusing `.66/.67` needs nothing); (3) control must land on `192.168.0.66` (DHCP reservation or static override post-install — fresh DHCP gave `.72`, which works for a test but worker `serverAddr` hardcodes `.66` in real rebuilds); (4) create the `duckdns-token` Secret in kube-system (ACME renewals); (5) create the CrowdSec bouncer key secret after LAPI first reconciles (`scripts/bootstrap-flux.sh --skip-bouncer` then manual); (6) two-node manifests pin some workloads to hostname `worker`/GPU — single-node test needed temporary patch + Flux suspend (in a real two-node rebuild this is a non-issue); (7) 4 GiB single node cannot fit the full stack simultaneously — for a real rebuild use two nodes ≥8 GiB as prod, or accept pod churn on one node.
  Git fixes landed from this test: security-audit + media Middlewares moved under apps ownership (fresh-bootstrap namespace deadlock), apps Kustomization gained the `crowdsec-bouncer` substitution (b8cca04, ee46571).
- **HA conversion + server3 build: PASS (2026-12-13).** Control converted SQLite→etcd in place (`clusterInit`, cold-tar + PBS backups first), server3 fresh-built on steamdeck via custom SSH-enabled ISO (Secure Boot off for the unsigned image; in-guest `nixos-generate-config` by-UUID — by-label root fails in initrd), worker converted agent→server. All three `control-plane,etcd` Ready; secrets-encryption hashes match on all members; Flux True throughout each step. New-node lessons folded into the HA section above: static DNS must use `192.168.0.42` (router doesn't answer for new hosts), `.68` NFS export added pre-boot, guest firewalls need peer-scrape ports (9100 LAN-wide + cAdvisor :8080 from all peer IPs) or floating Prometheus scrapes die, Prometheus pinned to control (monitoring ingress allows only traefik/intra-namespace). **Failure sim:** `systemctl stop k3s` on server3 → NotReady ≈50s, API via .66/.67 and Flux unaffected, restart rejoins cleanly, Jellyfin Healthy throughout. `scripts/verify-cluster.sh` PASS (3 nodes Ready, pbs124 fresh).
- **Balloon incident (2026-12-13):** a 3072MiB balloon *floor* on VM 123 starved the guest under pressure (Jellyfin OOMKilled, kubelet death). Floors are back to `balloon: 8080` (= no shrink possible). Do not set low balloon minimums on these VMs.
- **Containerd orphan cleanup (Alloy incident):** after host crashes, orphaned containerd-shim trees can survive with stale container IDs, holding ports/DB locks (`address already in use`, `lock DB directory`, missing snapshot dirs). Correct fix: identify shims whose `-id` is absent from `ctr -n k8s.io containers ls -q` and kill those shim trees only, then delete the affected pods. **Do not wipe the snapshotter directory alone** — that leaves content/snapshot inconsistency (`missing parent bucket`) breaking every recreated container; if a full containerd reset is ever required, wipe content + snapshots together and let kubelet re-pull.

## Reading Proxmox memory numbers (VM 121/123, investigated 2026-12-13)

Proxmox appears to report VM 121/123 as using nearly all 8080MiB while guests use ~2.5–3GiB. Verified root cause — **guest reporting is not broken; the metrics measure three different things:**

- `ballooninfo.free_mem` (pvestatd `status/current`) tracks guest **MemFree** exactly (VM 121: ballooninfo 1,720,950,784 B vs `/proc/meminfo` MemFree 1,687,620 kB sampled minutes apart; `virtio_balloon` module loaded, QGA ping OK).
- PVE `mem` = maxmem − MemFree, so guest **page cache counts as used** (VM 121: Cached 3,858,676 kB). True application usage is `MemTotal − MemAvailable` (121: 8,012,724 − 5,359,872 ≈ 2.5 GiB; 123 similar ~3 GiB).
- `memhost` = QEMU host RSS (anonymous pages touched). Guest cache + working set fault most of guest RAM in over time, so RSS grows toward the configured max regardless of balloon (VM 123: 8,240,628 kB RSS ≈ full; VM 121: ~5.5 GiB and climbing as cache refills).

Balloon state: device present, `balloon: 8080` on both VMs (actual = min = max = 8,472,494,080 B) — **shrink is impossible, ballooning is effectively disabled**; this is deliberate after the 2026-12-13 incident where a 3072MiB floor starved the worker guest (Jellyfin OOMKilled, kubelet death). Do not lower balloon minimums on these VMs; host RAM safety comes from the drill-script memory guard and not overcommitting clones, not from balloon reclaim. There is no Proxmox setting that makes the UI use MemAvailable; judge guest pressure from inside the guest (`/proc/meminfo` MemAvailable), and host pressure from `free` MemAvailable + swap.

## Routine verification (already automated)

- Backup freshness: watchdog Pushgateway metrics + `BackupAge*` alerts (15m/30m cadence).
- Restic integrity: weekly `restic check` (`restic-check.timer`, pve) + weekly single-file restore/hash test (`restic-restore-test.timer`) pushing `backup_restore_test_*`; alerts `BackupRestoreTestFailed` / `BackupRestoreTestTooOld`.
- PBS restore drills: monthly `backup-drill-121` (grayson) / `backup-drill-123` (pve) timers — restore latest to VMID 999, detached NIC (and passthrough), boot + agent ping, destroy. Same metrics/alerts.
- Security audit: CronJob every 6h (`security-audit` in monitoring) pushing `security_audit_*`; alerts on findings/staleness. Manual run: `kubectl -n monitoring create job --from=cronjob/security-audit audit-manual`.

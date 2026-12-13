# Flux bootstrap & recovery

Flux reads this **public** GitHub repository over HTTPS (no deploy key). Encrypted Secrets in Git are decrypted with the SOPS age key held in the `sops-age` Secret in `flux-system` — that Secret is the single bootstrap credential besides the NixOS/K3s host access itself. Without it, only the three SOPS-encrypted monitoring secrets fail to decrypt; the rest of the cluster reconciles normally.

## Bootstrap a fresh cluster (order matters)

1. **Nodes first (outside Flux):** build/provision control + worker from the NixOS flake in this repo (`nixos/hosts/*`, flake outputs `control`/`worker`). Worker joins via `/etc/rancher/k3s/token` (provisioned out-of-band, root-only — never in Git). Worker VM (123) also needs, on the hypervisor: OVMF + `machine: q35`, `hostpci0: 0000:00:02.0,pcie=1` (Intel iGPU for VAAPI), 44G disk, agent channel recommended (`agent: 1`).
2. **Flux controllers:** apply the vendored components (versions pinned in-file):
   ```bash
   kubectl apply -f kubernetes/clusters/homelab/flux-system/gotk-components.yaml
   kubectl apply -f kubernetes/clusters/homelab/flux-system/gotk-sync.yaml   # GitRepository + flux-system Kustomization
   ```
3. **SOPS age key:** create the `sops-age` Secret in `flux-system` from the owner’s offline age key (`key.txt`). Flux `decryption.provider: sops` on the `infrastructure`/`apps` Kustomizations needs it before encrypted Secrets apply.
4. **Bouncer key (CrowdSec):** after CrowdSec LAPI is up, create the bouncer and store its key:
   ```bash
   kubectl -n crowdsec exec deploy/crowdsec-lapi -- cscli bouncers add traefik-bouncer
   kubectl -n flux-system create secret generic crowdsec-bouncer \
     --from-literal=CROWDSEC_BOUNCER_KEY=<key> --dry-run=client -o yaml | kubectl apply -f -
   ```
   (Flux substitution injects it into the Traefik middleware; see `kubernetes/clusters/homelab/infrastructure.yaml`.)
5. **Reconcile:** let Flux apply `infrastructure` (NFS CSI, CoreDNS custom forward, CrowdSec, Traefik HelmChartConfig) then `apps` (media, monitoring, homepage, network policies). Media config PVCs re-seed from backups (see `pbs-recovery.md`) — Git holds manifests, not application data.
6. **Edge/host steps (manual, documented in `public-edge.md`):** NPMplus proxy host, DuckDNS, router forwards, AdGuard wildcard, VM 123 passthrough, PBS job, Restic watchdog install (`hosts/pve/`).

## Recovery if Flux itself breaks

- Stuck/stale Kustomization: `kubectl -n flux-system annotate kustomization <name> reconcile.fluxcd.io/requestedAt="$(date +%s)" --overwrite` forces reconcile; check `kubectl -n flux-system get kustomizations,helmreleases` and controller logs (`kubectl -n flux-system logs deploy/kustomize-controller`).
- Artifact/revision problems: the `flux-system` GitRepository points at `https://github.com/FalloutFanaticc/home-lab` branch `main`; a bad commit can be rolled forward by reverting it (preferred) — Flux prunes to the reverted state.
- Controller pod deaths: they are plain Deployments in Git (`gotk-components.yaml`); deleting a pod self-heals. Deleting the whole `flux-system` namespace is recoverable by re-applying step 2 + the `sops-age` Secret (step 3) — workloads keep running meanwhile (no controller = no changes, not an outage).
- **Never** edit cluster objects that Flux owns as a fix without committing the same change to Git — Flux will revert manual edits (by design; this caught us once with the Prometheus ConfigMap).

## Verification checklist

```bash
kubectl -n flux-system get kustomizations,helmreleases,gitrepositories
kubectl get nodes,hpa -A 2>/dev/null; kubectl get pods -A --no-headers | grep -v Running
curl -s http://jellyfin.home.lab/health && curl -s https://jellyfin.fanaticc.duckdns.org/health
```

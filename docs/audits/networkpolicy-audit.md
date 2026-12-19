# Kubernetes NetworkPolicy Audit (2026-12-13)

> **Correction (2026-12-18):** the cluster has been a **three-server embedded-etcd HA cluster** since 2026-12-13 (`control`, `worker`, `server3`); this audit was written when it had one server plus one agent. The policies themselves remain valid; see `docs/runbooks/networkpolicy.md`.

Scope: all namespaces, workloads, Services, existing policies, and
observed traffic paths in the production K3s cluster (control + worker).
Enforcement: K3s embedded kube-router (per-pod FORWARD chains with
REJECT denies; verified live — connection-refused on denied flows,
programming latency ~30–120s after pod/policy creation).

## Coverage matrix (after this audit's changes)

| Namespace | Pods | Default-deny? | Notes |
|---|---|---|---|
| media | 9 | Yes (pre-existing) | + DNS, downloaders, internet 80/443 (accepted: metadata/plugin fetches) |
| downloaders | 2 | Yes (pre-existing) | Gluetun/Qbit ingress scoped (LAN/media/traefik) |
| monitoring | 15 | Yes (pre-existing) | + 6443 node-IP API egress fix; internet 443 scoped |
| homepage | 1 | Yes (pre-existing, narrowed) | LAN egress now per-host widget targets only |
| crowdsec | 4 | Yes (pre-existing) | + monitoring ingress 6060 (LAPI metrics) |
| flux-system | 4 | gotk policies, **tightened** | egress was allow-all `[{}]`; now intra + DNS + API + internet 443 |
| default | 6 (all Completed debug) | **Added** | DNS+API egress only |
| kube-node-lease | 0 | **Added** (deny-all) | No pods by design |
| kube-public | 0 | **Added** (deny-all) | No pods by design |
| kube-system | 11 | **Added, scoped** | Deny applies to coredns/metrics-server/local-path/ddns-updater; **traefik, svclb, CSI NFS pods excluded** (see gaps) |

## Gaps found and disposition

1. **kube-system had no policies at all** (highest-value gap). Fixed for
   coredns/metrics/local-path/ddns-updater (deny + DNS/API/scoped allows).
   Traefik, svclb (klipper) and CSI NFS pods are **deliberately excluded**:
   klipper binds host ports and its traffic is evaluated in the host INPUT
   path — any deny selecting those pods REJECTs the public edge (verified:
   external Jellyfin broke, internal kept working; revert restored it
   instantly). Their protection remains host firewall + router forwards +
   TLS + Traefik middlewares (CrowdSec). CSI pods are hostNetwork
   (policy-transparent for host flows).
2. **Explicit `ipBlock: 0.0.0.0/0` ingress is broken on this kube-router**
   (svclb/traefik SRC ipsets never populated → REJECT). Use no-`from`
   ingress rules (ports only) for allow-from-anywhere. Egress
   `0.0.0.0/0` with `except` worked (traefik/ddns egress verified) —
   keep, but re-verify egress after any change.
3. **Flux gotk defaults were permissive**: egress `[{}]` (all), scraping
   from all namespaces, webhooks from all namespaces. Tightened in the
   vendored `gotk-components.yaml` (documented divergence — reapply after
   Flux upgrades; there are no Receiver objects, so webhook ingress is
   intra-namespace only now).
4. **Homepage LAN egress was `192.168.0.0/24` × 7 ports** — narrowed to the
   seven exact widget hosts/ports from `homepage/config.yaml`; also fixed
   two widgets the old rule silently blocked (`.42:80`, `.34:8787`).
5. **NodePort admin surfaces** (Grafana 30300, Prometheus 30900, Homepage,
   Qbit/slskd): pod ingress policies already deny LAN-direct access except
   via Traefik routes (verified by policy design: monitoring ingress is
   traefik + intra-namespace only) — NodePorts are effectively vestigial
   for LAN clients; keep for emergency/port-forward use. K3s API 6443 is
   host-firewall controlled (NixOS), not a pod policy matter.
6. **Accepted broad-but-scoped rules** (documented, port-scoped):
   media internet egress TCP 80/443 except-private (metadata/CDN fetchers);
   monitoring internet 443 (Blackbox public probe + Telegram alerts);
   CrowdSec internet 443 (CAPI blocklist downloads); Traefik egress to pod CIDR any
   port (proxy to arbitrary backends by design).
7. **Programming-latency trap:** kube-router programs per-pod chains
   ~30–120s after pod/policy creation. Connections in that window may
   succeed *despite* a deny policy — always verify enforcement ≥60s after
   creation (both the default-ns test and API-svc quirks traced to this).

## Verified flows (post-change, settled ≥90s)

- DNS resolution from pods (monitoring/default) ✓
- Kubernetes API from pods via node-IP endpoint (401 unauthenticated = reachable) ✓
- Jellyfin internal (`.67:80` Host) + external (public HTTPS, prod cert) + HTTP→HTTPS redirect ✓
- Grafana/Homepage via Traefik (200) ✓
- Flux reconciliation after egress tightening (all True, artifact fetch OK) ✓
- Fresh NFS PVC mount from a new pod in `media` ✓
- Prometheus targets/alerts (21 rules, none firing) via `scripts/verify-cluster.sh` ✓
- Deny enforcement: internet egress from `default` pod refused; ingress to
  deny-all pod from another namespace refused ✓

## Residual risks / future work

- kube-system traefik/svclb/CSI pods remain policy-free by necessity
  (host-port datapath) — revisit if klipper is ever replaced.
- Egress to the internet is port-scoped but destination-broad where the
  application fundamentally needs it (media fetchers, ACME, DDNS checkers).
- No CNI-level encryption or mTLS between pods (plain pod CIDR HTTP);
  acceptable on this LAN-only cluster, documented in the audit history.

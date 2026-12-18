# NetworkPolicy map & change procedure

Full audit: `docs/audits/networkpolicy-audit.md`. Enforcement is K3s embedded
kube-router (per-pod FORWARD chains, REJECT denies). Policies are
declarative in Git; Flux applies them. **Verify after ≥90s settle** —
kube-router programming lags pod/policy creation by ~30–120s, and early
checks can pass traffic that will later be denied (and vice versa).

## Where policies live

| Namespace | Owned by | File |
|---|---|---|
| media, downloaders | apps | `kubernetes/apps/network-policies/{media,downloaders}.yaml` |
| monitoring | apps | `kubernetes/apps/network-policies/monitoring.yaml` |
| homepage | apps | `kubernetes/apps/network-policies/homepage.yaml` |
| crowdsec | apps | `kubernetes/apps/network-policies/crowdsec.yaml` |
| authentik | apps | `kubernetes/apps/network-policies/authentik.yaml` |
| default | infrastructure | `kubernetes/infrastructure/default-denied/` (deny + DNS/API egress) |
| kube-system | infrastructure | `kubernetes/infrastructure/kube-system/` (deny scoped to coredns/metrics/local-path/ddns; **traefik/svclb/CSI excluded — see below**) |
| kube-node-lease, kube-public | infrastructure | `kube-system/empty-ns-netpol.yaml` (deny-all, no pods) |
| flux-system | vendored gotk | `kubernetes/clusters/homelab/flux-system/gotk-components.yaml` (locally tightened; reapply after Flux upgrades) |

## Non-obvious rules (read before editing)

- **Public edge datapath:** router → node `:80/:443` → klipper svclb (host
  ports) → Traefik pod → backends. Policies selecting svclb/traefik pods in
  `kube-system` REJECT external traffic in the host INPUT path even when
  FORWARD chains look correct (verified live twice). Those pods are
  selected by **no** policy — do not “fix” this by adding policies for them
  without a maintenance window and immediate external-path testing.
  CSI NFS pods are hostNetwork (policy-transparent for host flows) and are
  also excluded from the kube-system deny scope.
- **`ipBlock: 0.0.0.0/0` ingress is broken here** (ipsets never populated
  for svclb/traefik; external SYNs REJECTed). For allow-from-anywhere
  ingress use a ports-only rule (no `from`). Egress `0.0.0.0/0` with
  `except` works (verified: ACME/DDNS/monitoring internet egress).
- **API access from pods:** `kubernetes.default.svc` (10.43.0.1) intermittently
  refuses connections from some pods (pre-existing kube-proxy quirk);
  the reliable endpoint is `https://192.168.0.66:6443`. Egress rules include
  both. Long-lived watches (KSM/Alloy) predate policies and keep working.
- **Programming latency:** after any policy change, wait ≥90s before
  judging, and re-test the exact flows you changed. Denies are REJECT
  (connection refused), not timeouts.
- **Flux gotk divergence:** `gotk-components.yaml` NetworkPolicies are
  locally tightened (egress/scraping/webhooks). `flux upgrade` regenerates
  the file — reapply the tightening (see audit report) or the audit
  CronJob’s intent silently reverts to allow-all egress.

## Change procedure

1. Edit the owning file above; add a comment explaining the rule.
2. `kubectl kustomize` build + kubeconform (CI does this too).
3. Commit, push, annotate the owning Flux Kustomization.
4. Wait ≥90s, then verify: `scripts/verify-cluster.sh`, DNS from a pod,
   Jellyfin int+ext, Grafana/Homepage routes, Flux True, and the specific
   flow you changed (fresh test pod in the affected namespace).
5. If anything breaks: `kubectl -n <ns> delete netpol <policy>` (instant
   revert), reconcile Git to the fixed version, re-verify.

## Emergency revert (all hardening)

```bash
# kube-system policies (the risky ones)
kubectl -n kube-system delete netpol default-deny allow-intra-kube-system \
  allow-api-dns-egress allow-dns allow-metrics-server allow-ddns-updater
# default namespace
kubectl -n default delete netpol default-deny allow-dns-api-egress
```

Then fix forward in Git and re-apply via Flux.

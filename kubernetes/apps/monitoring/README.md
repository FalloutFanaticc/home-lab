# Monitoring

## Deployed monitoring stack

The GitOps monitoring stack is managed by Flux in the `monitoring` namespace.

- Prometheus: metrics collection and 15-day retention; NodePort 30900.
- Grafana: dashboards and provisioned Prometheus/Loki data sources; NodePort 30300.
- Grafana image renderer: internal ClusterIP service on port 8081.
- Loki 3.5.1: log storage with 7-day retention; ClusterIP service on port 3100. This avoids the zero-byte structured-metadata accounting bug present in 3.5.0.
- Alertmanager: alert routing to Telegram; ClusterIP service on port 9093.
- Proxmox VE exporter: exports metrics from both Proxmox hosts; ClusterIP service on port 9221.
- Alloy: Kubernetes Pod log collection through the Kubernetes API; ClusterIP service on port 12345.
- cAdvisor: DaemonSet exposing K3s node/container metrics on TCP 8080 on each K3s node.

Persistent data remains on the existing NFS-backed PVCs: Prometheus 10Gi, Grafana 5Gi, Loki 10Gi, Alertmanager 2Gi, and Alloy 1Gi.

## Scrape targets

Prometheus scrapes:
- Itself, Alertmanager, Loki, and Alloy.
- Proxmox hosts `192.168.0.35`, `192.168.0.28`, and `192.168.0.74` (steamdeck, since 2026-12-13) through pve-exporter.
- K3s nodes `192.168.0.66:8080`, `192.168.0.67:8080`, and `192.168.0.68:8080` through the cAdvisor DaemonSet. Prometheus is pinned to `control` (monitoring ingress NetPolicies only allow traefik/intra-namespace sources; NodePort access needs same-node delivery) — guest firewalls allow :9100/:8080 scrapes peer-to-peer regardless of placement.
- Legacy Docker-host cAdvisor endpoints `192.168.0.20:8080` and `192.168.0.34:8080`.
- CrowdSec LAPI at `192.168.0.27:6060`.

The legacy cAdvisor endpoints remain intentionally configured until the Docker hosts are retired or their monitoring responsibility is explicitly moved. Do not remove them just because the K3s DaemonSet is running.

## Grafana image rendering

The renderer is internal-only and is reached at `http://grafana-renderer:8081/render`. The renderer authentication token is currently sourced from the existing SOPS-encrypted `grafana-admin/admin-password` key so no plaintext credential is added to Git. This is a bootstrap reuse of the existing secret; replace it with a dedicated SOPS-encrypted renderer token before exposing the renderer outside the cluster or broadening network access.

## Secrets

The Flux Kustomization references SOPS-encrypted Secret manifests:
- `grafana-secret.yaml`: Grafana admin credential.
- `pve-exporter-secret.yaml`: Proxmox exporter credentials.
- `alertmanager-secret.yaml`: Telegram bot token and chat ID.

The corresponding `*.example.yaml` files contain placeholders only. Do not copy plaintext values into Git, chat, issue trackers, or shell command arguments. Keep the age private identity outside Git and outside the Nix store.

To verify locally from the repository root on the control node:

```sh
nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/monitoring/grafana-secret.yaml >/dev/null
nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/monitoring/pve-exporter-secret.yaml >/dev/null
nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/monitoring/alertmanager-secret.yaml >/dev/null
kubectl kustomize kubernetes/apps/monitoring >/tmp/monitoring-rendered.yaml
```

The local age identity must be available to SOPS. The age private identity must remain outside Git and outside the Nix store.

## Migration boundary and retirement

Homepage is managed as a separate application in `kubernetes/apps/homepage`; it is not part of the monitoring namespace or monitoring stack. Keep the legacy Docker monitoring stack running until:
1. All Prometheus targets are healthy or explicitly understood.
2. Grafana dashboards, data sources, and image rendering work.
3. Loki receives and can query Kubernetes logs without recurring ingestion errors.
4. Telegram alert delivery is verified with a test alert.
5. Both legacy cAdvisor endpoints are confirmed redundant or their hosts are retired.
6. Recovery from the existing PVCs and encrypted secrets is documented and tested.

Do not remove legacy Docker services or their data volumes before these checks pass.

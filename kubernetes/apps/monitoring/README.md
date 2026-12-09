# Monitoring

## Deployed baseline

The Kubernetes monitoring baseline has Prometheus, Grafana, and Loki deployed with persistent volumes.

- Prometheus: metrics collection, 15-day retention; NodePort 30900.
- Grafana: dashboards and provisioned Prometheus/Loki data sources; NodePort 30300.
- Loki: log storage, 7-day retention; ClusterIP service on port 3100.

Existing PVCs are retained: Prometheus 10Gi, Grafana 5Gi, and Loki 10Gi, using the `nfs-kubernetes` StorageClass.

## Additional manifests in Git

The repository now includes manifests for:
- Proxmox VE exporter.
- Alertmanager with Telegram receiver configuration.
- Grafana Alloy for Kubernetes Pod log collection through the Kubernetes API.

Do not describe these three additions as operational until their live Deployments, services, Prometheus targets, Loki ingestion, and Telegram delivery have been verified after Flux reconciliation. Keep the legacy Docker monitoring stack running until this verification is complete.

## Secrets

The Flux Kustomization references SOPS-encrypted Secret manifests:
- `pve-exporter-secret.yaml`: Proxmox exporter credentials.
- `alertmanager-secret.yaml`: Telegram bot token and chat ID.

The corresponding `*.example.yaml` files contain placeholders only. Do not copy plaintext values into Git, chat, issue trackers, or shell command arguments. Keep the age private identity outside Git and outside the Nix store.

To verify locally from the repository root on the control node:

```sh
nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/monitoring/pve-exporter-secret.yaml >/dev/null
nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/monitoring/alertmanager-secret.yaml >/dev/null
kubectl kustomize kubernetes/apps/monitoring >/tmp/monitoring-rendered.yaml
```

The local age identity must be available to SOPS. Commit only encrypted Secret files.

## Scrape targets and log collection

The Prometheus configuration includes the Proxmox hosts, legacy cAdvisor endpoints, and CrowdSec LAPI in addition to in-cluster services. The cAdvisor and CrowdSec targets are retained legacy endpoints; verify reachability and target status in Prometheus.

Alloy's manifest uses Kubernetes API Pod log streaming. It does not provide node journal or host log collection. Confirm Loki ingestion and labels before relying on it.

## Migration boundary

The image renderer and Homepage are not part of this monitoring migration. Migrate them separately if required. Do not remove legacy services until equivalent functionality, alerts, dashboards, and recovery have been tested.

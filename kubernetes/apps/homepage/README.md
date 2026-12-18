# Homepage

**Definition:** [Homepage](https://gethomepage.dev) is a self-hosted application dashboard.
**Use:** one start page that links every homelab service with live widgets (system resources, Kubernetes, media apps).

Homepage is deployed independently from the monitoring stack in the `homepage` namespace.

## Deployment

- Image is pinned to `ghcr.io/gethomepage/homepage:v2.9.1`.
- Flux manages the ConfigMap, Deployment, Service, ServiceAccount, and read-only cluster discovery permissions.
- NodePort `30005` is exposed on the K3s nodes; the Traefik route is [`homepage.home.lab`](http://homepage.home.lab) (behind Authentik forward auth).
- No Docker socket is mounted. Docker-backed Portainer cards remain configured as external Portainer widgets.
- Kubernetes Ingress discovery is enabled. The Homepage ServiceAccount can list namespaces, pods, nodes, Ingresses, and metrics; it cannot modify cluster resources.
- Runtime logs use an ephemeral `emptyDir`; dashboard configuration is declarative in this directory.

## Secrets

`homepage-secret.example.yaml` contains key names and placeholders only. It is not deployed.

1. Copy the example to `homepage-secret.yaml`.
2. Replace every placeholder with a newly rotated credential. Do not reuse credentials that were pasted into chat.
3. Encrypt the file with the repository's SOPS age recipient:

   ```sh
   nix shell nixpkgs#sops --command sops --encrypt --in-place kubernetes/apps/homepage/homepage-secret.yaml
   ```

4. Add `homepage-secret.yaml` to this directory's `kustomization.yaml` resources only after it is encrypted.
5. Validate decryption locally:

   ```sh
   nix shell nixpkgs#sops --command sops --decrypt kubernetes/apps/homepage/homepage-secret.yaml >/dev/null
   ```

The Deployment treats the Secret as optional so Homepage can start before credentials are provisioned. Widgets requiring missing credentials will not work until the encrypted Secret is added.

## Access and migration

- NodePort: `http://192.168.0.66:30005` or `http://192.168.0.67:30005`.
- Keep the old Docker Homepage container running until the K3s dashboard, service widgets, and reverse-proxy route have been verified.
- Do not delete `/opt/homepage/config` or the old container during initial validation.
- The old Open-Meteo widget used placeholder coordinates and is omitted. The resources and Kubernetes cluster widgets are retained.

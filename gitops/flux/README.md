# Flux CD

Flux is bootstrapped in the `homelab` K3s cluster and configured to reconcile the public `FalloutFanaticc/home-lab` repository's `main` branch over anonymous HTTPS from `kubernetes/clusters/homelab`. No Git deploy key or repository credential is required for this public source.

## Verify reconciliation

Run on the control VM:

```sh
sudo k3s kubectl -n flux-system get pods
sudo k3s kubectl get kustomizations -A
sudo k3s kubectl get gitrepositories -A
sudo k3s kubectl get helmreleases -A
```

Check controller logs if a resource is not ready:

```sh
sudo k3s kubectl -n flux-system get events --sort-by=.lastTimestamp
sudo k3s kubectl -n flux-system logs deployment/kustomize-controller --since=15m
sudo k3s kubectl -n flux-system logs deployment/source-controller --since=15m
```

## Change workflow

1. Make changes in a feature branch.
2. Render affected Kustomizations locally with `kubectl kustomize`.
3. Verify every referenced SOPS file decrypts with the locally held age identity.
4. Review the diff and merge to `main`.
5. Confirm Flux has reconciled the expected Git revision and resources.

Do not commit GitHub tokens, kubeconfigs, K3s join tokens, age private keys, or plaintext Secret manifests.

Flux deploys Kubernetes resources. It does not configure Proxmox or rebuild NixOS VMs.

# Applications

Application manifests are grouped by purpose. Each workload should have a Kustomize entry point and explicit resource, storage, secret, health-check, ingress, and backup requirements.

A directory or manifest is not proof of deployment. Check the corresponding Flux Kustomization, Kubernetes Deployment/StatefulSet, PVC, and service health before documenting a workload as operational.

Admin web UIs are protected by Traefik forward auth against Authentik: each namespace with protected IngressRoutes carries an `authentik-forwardauth.yaml` (forward-auth Middleware, ExternalName Service to the outpost, and the `/outpost.goauthentik.io` route). Jellyfin and Seerr are excluded; see `docs/runbooks/authentik.md`.

Keep network-edge and recovery-critical services independent of the cluster where practical. Migrate stateful applications individually and preserve a tested rollback path.

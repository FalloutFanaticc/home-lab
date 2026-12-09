# Applications

Application manifests are grouped by purpose. Each workload should have a Kustomize entry point and explicit resource, storage, secret, health-check, ingress, and backup requirements.

A directory or manifest is not proof of deployment. Check the corresponding Flux Kustomization, Kubernetes Deployment/StatefulSet, PVC, and service health before documenting a workload as operational.

Keep network-edge and recovery-critical services independent of the cluster where practical. Migrate stateful applications individually and preserve a tested rollback path.

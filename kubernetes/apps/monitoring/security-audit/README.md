# Security audit

**Definition:** a read-only in-cluster audit workload.
**Use:** periodically inspects the cluster (pods, services, service accounts, workloads, RBAC, network policies, IngressRoutes) and reports on security posture.

- Runs as a Deployment in the `monitoring` namespace with a dedicated ServiceAccount.
- The ClusterRole only grants `get`/`list` on read-only resources - it cannot modify the cluster (see [`rbac.yaml`](rbac.yaml)).
- Keep it read-only; any write permission added here widens the blast radius of the audit pod.

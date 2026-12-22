# Runbooks

Operational procedures to follow before making production changes.

## Index

| Runbook | Definition | Use it for |
|---|---|---|
| [RHEL node migration plan](rhel-node-migration-plan.md) | Ordered, reversible node-by-node NixOS→RHEL conversion | Executing the migration with hold points and rollback |
| [RHEL migration readiness](rhel-migration-readiness.md) | Evidence-based recon, target design and decisions | Understanding hardware, state, credentials and scope |
| [Authentik SSO / forward auth](authentik.md) | Identity provider and forward-auth setup | Adding/removing protected admin pages, logging in, troubleshooting SSO redirects; Jellyfin exclusion |
| [Disaster recovery / rebuild](dr-rebuild.md) | Cluster rebuild and etcd recovery procedure | Rebuilding nodes, converting the datastore, restoring etcd snapshots |
| [Flux bootstrap recovery](flux-bootstrap-recovery.md) | Re-bootstrapping Flux | Recovering GitOps reconciliation after a cluster loss |
| [NetworkPolicy map](networkpolicy.md) | How NetworkPolicies are organized and enforced | Editing policies, understanding kube-router quirks |
| [PBS recovery](pbs-recovery.md) | Proxmox Backup Server restore | Restoring VMs from PBS backups |
| [Public edge](public-edge.md) | Internet → Jellyfin/Authentik traffic path | Changing router forwards, TLS/ACME, CrowdSec at the edge |
| [Rebuild RKE2 from Git](rebuild-rke2-from-git.md) | From-scratch rebuild procedure + secrets inventory | Rebuilding the RKE2 cluster from the repo alone; join-token rotation |
| [qBittorrent WebUI Unauthorized](qbittorrent-webui-unauthorized.md) | 401 on browser login behind Traefik | Fixing `passHostHeader` / Host-Origin mismatches |

Historical audits and migration notes live under [`docs/audits/`](../audits/).
| [Known gaps](known-gaps.md) | Accepted limitations of the current cluster | Reviewing what is not yet deployed/protected |

# Kubernetes backup scope

Flux can recreate declared Kubernetes resources, but it cannot recreate the contents of persistent volumes or databases.

The recorded Restic source currently includes `/mnt/media/kubernetes`. Confirm which NFS-backed PVC data is actually stored under that path and whether database files are captured consistently. Do not assume all PVCs or application state are covered.

A complete recovery plan must include:
1. K3s datastore backup appropriate to the configured datastore.
2. PVC and underlying NFS data protection.
3. Application-consistent database dumps or database-native backups.
4. SOPS-encrypted source manifests and a separately stored age private identity.
5. A second backup copy independent of the source disk and host.
6. A clean-cluster restore drill that verifies application integrity.

Record tested commands, dates, and gaps in the restore runbook.

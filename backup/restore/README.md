# Restore drills

A successful Restic snapshot or repository check is not a complete restore test.

For each stateful workload, record and test:
- Required NixOS, K3s, and storage prerequisites.
- Recovery of the SOPS age identity and encrypted secrets.
- K3s datastore restoration.
- Persistent-volume and database restoration order.
- Application-level integrity checks.
- DNS and ingress cutover requirements.
- Recovery point objective and recovery time objective.

The existing Restic sample restore has been tested, but the current repository is on the same physical storage device as its source. Include a separate-host/off-site restore test when an independent destination is available.

# PowerDNS (authoritative + recursor + admin)

**Purpose:** centralized DNS platform for the homelab cluster (authoritative zones via PowerDNS Auth, recursive resolution via PowerDNS Recursor, management via PowerDNS-Admin).

## Components

- `powerdns-mariadb` (MariaDB 11.4, PVC) — backend DB for pdns-auth.
- `pdns-auth` (PowerDNS Authoritative 4.9, gmysql) — authoritative DNS + HTTP API (`:8081`). Service `pdns-auth.powerdns.svc.cluster.local`.
- `pdns-recursor` (PowerDNS Recursor 4.9, **DaemonSet** on all nodes, `hostPort 53` UDP/TCP) — client-facing resolver. Forwards `home.lab` / `homelab` to `pdns-auth`, forwards all other queries upstream (1.1.1.1/1.0.0.1/9.9.9.9). This is the redundant component (runs on every RKE2 node).
- `pdns-admin` (PowerDNS-Admin) — web UI at `https://pdns.home.lab` (LAN TLS).

## Redundancy / limits

- Recursor is redundant (DaemonSet on control/worker/server3). Auth and MariaDB are single-replica (singleton). If auth/DB is down, `home.lab` resolution fails but upstream forwarding still works.
- Pi-hole (`192.168.0.42`, CT 104 on grayson) remains the active DHCP/client DNS until you cut over.
- CoreDNS-lan (previous test) must be scaled down before recursor can bind hostPort 53 on control.

## Cutover

1. Scale down CoreDNS-lan: `kubectl -n coredns-lan scale deploy/coredns-lan --replicas=0`.
2. Confirm recursor answers on all nodes: `dig @192.168.0.80 home.lab`, `dig @192.168.0.81 google.com`, `dig @192.168.0.82 jellyfin.home.lab`.
3. Create `home.lab` zone in pdns-auth (via pdns-admin UI or pdnsutil API) and add records pointing to `192.168.0.80` (or per-service IPs).
4. Point router/DHCP DNS to the three node IPs (`192.168.0.80,192.168.0.81,192.168.0.82`); keep Pi-hole as fallback initially.
5. After validation, retire Pi-hole CT 104.

## Secrets

SOPS-encrypted in `secret.yaml` (age key). Never commit plaintext.

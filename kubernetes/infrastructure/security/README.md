# CrowdSec

**Definition:** an open-source, behaviour-based intrusion detection and prevention system.
**Use:** parses Traefik access logs and the AppSec (WAF-style) stream, then bans abusive IPs at the edge via the Traefik bouncer plugin.

- Installed with the [CrowdSec Helm chart](helmrelease.yaml) in the `crowdsec` namespace: LAPI (local API), an agent DaemonSet on every node, and an AppSec component.
- Enforces a narrow high-confidence profile; most scenarios are still in simulation mode (see the comments in `helmrelease.yaml`).
- Network policy: [`kubernetes/apps/network-policies/crowdsec.yaml`](../../apps/network-policies/crowdsec.yaml).
- The Traefik bouncer middleware lives in `kubernetes/apps/media/middlewares.yaml` and is applied per IngressRoute.
- Useful: `kubectl -n crowdsec exec deploy/crowdsec-lapi -- cscli decisions list`.

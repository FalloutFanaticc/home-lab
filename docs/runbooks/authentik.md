# Authentik (SSO / forward auth)

Authentik is the identity provider that guards the homelab admin pages. It
runs in the `authentik` namespace and is managed by Flux from
`kubernetes/infrastructure/authentik/`. It is deployed on both the K3s
cluster and the RKE2 test cluster; the RKE2-specific Flux wiring lives in
`kubernetes/test-cluster/flux-sync.yaml` and
`kubernetes/test-cluster/authentik-forwardauth/`.

## Endpoints

| Purpose | URL |
| --- | --- |
| Authentik web UI / admin | `https://authentik.fanaticc.duckdns.org` |
| Forward-auth browser flows | `http://auth.home.lab` |
| Forward-auth check (internal) | `http://authentik-server.authentik.svc.cluster.local/outpost.goauthentik.io/auth/traefik` |

The forward-auth URL must live under the cookie domain (`home.lab`), because
the outpost callback session cookie is scoped to `home.lab`; a callback on the
DuckDNS host silently loses the cookie and returns 400. Protected admin pages
stay LAN-only on `*.home.lab`; only the Authentik admin UI itself is public,
over HTTPS. On the RKE2 test cluster the Authentik admin UI also resolves to
the test ingress (`192.168.0.80`) and uses cert-manager's DuckDNS wildcard
TLS via the default TLSStore instead of Traefik's ACME `le` resolver, and
PostgreSQL uses `local-path` storage. Rancher is served as
`rancher.home.lab` (rather than `rancher.homelab`) so the domain-level
provider matches it.

## What is protected

Forward auth is applied per IngressRoute via the per-namespace
`authentik-forwardauth` Middleware:

- `homepage.home.lab`
- `grafana.home.lab`, `prometheus.home.lab`, `pushgateway.home.lab`
- `sonarr/radarr/lidarr/prowlarr/cleanuparr/checkrr/muxarr.home.lab`,
  `navidrome.home.lab` (LAN host only)
- `qbittorrent/slskd/soularr.home.lab`
- `drawio.home.lab`
- `nextcloud.home.lab`
- `technitium.home.lab`, `speedtest.home.lab` (RKE2 test cluster)
- `rancher.home.lab` (RKE2 test cluster)
- `vault.home.lab/admin` only (RKE2 test cluster); normal vault user login
  remains on Vaultwarden's own auth

Deliberately **not** protected:

- **Jellyfin** (`jellyfin.home.lab`, `jellyfin.fanaticc.duckdns.org`) -
  forward auth would break TV/native clients. For web clients use the
  Jellyfin **SSO Authentication** plugin instead (dashboard → Plugins →
  Catalog), pointing it at an OIDC provider you create in Authentik. The
  plugin adds an SSO button to the web login page; native clients keep
  using normal Jellyfin accounts.
- **Seerr** - user-facing request portal with its own accounts.

## GitHub SSO

GitHub OAuth is configured as an Authentik **OAuth Source** (`github`), so
"Continue with GitHub" appears on the login page for every Authentik flow
(including forward-auth redirects). The source is declared in
`kubernetes/infrastructure/authentik/github-oauth-blueprint.yaml` and reads
its credentials from `!Env GITHUB_OAUTH_CLIENT_ID` /
`GITHUB_OAUTH_CLIENT_SECRET` in the SOPS-encrypted `authentik-config` Secret.

The matching GitHub OAuth App (personal account `FalloutFanaticc`) is
registered with:

- **Homepage URL:** `https://authentik.fanaticc.duckdns.org`
- **Authorization callback URL:**
  `https://authentik.fanaticc.duckdns.org/source/oauth/callback/github/`

Rotating the client secret: update `authentik-config` with SOPS, commit, and
restart `deploy/authentik-server` and `deploy/authentik-worker` so the new
env values are picked up (blueprint hashing re-applies the source with the
new credentials).

By default **any GitHub account** can sign in and enroll. To restrict access
to specific accounts, add an expression policy to the source's authentication
or enrollment flow, e.g. checking `request.context["source"].slug == "github"`
and `user.username == "FalloutFanaticc"`, or restrict by org membership.

## First login

The bootstrap admin (`akadmin`) is created on first start from the
SOPS-encrypted `authentik-config` Secret:

```sh
cd /path/to/home-lab
sops -d kubernetes/infrastructure/authentik/secrets.yaml | \
  grep -E 'BOOTSTRAP_(EMAIL|PASSWORD|TOKEN)'
```

Log in at the public URL, then **change the password** in the UI
(Directory → Users → akadmin). The bootstrap values only apply on the very
first start and are not re-applied afterwards.

## Layout

- `helmrelease.yaml` - Authentik Helm chart (server, worker, PostgreSQL).
- `secrets.yaml` - SOPS-encrypted `authentik-config` (secret key, DB
  credentials, bootstrap) and `authentik-postgresql` (DB passwords).
- `blueprint-configmap.yaml` - declares the domain-level forward-auth proxy
  provider, its Application, and attaches it to the embedded outpost.
- `github-oauth-blueprint.yaml` - declares the GitHub OAuth source and binds
  it to the default identification/login stage.
- `ingressroute.yaml`, `middlewares.yaml` - public HTTPS entrypoint with
  security headers, rate limits, and the CrowdSec bouncer.
- `kubernetes/apps/network-policies/authentik.yaml` - default-deny
  network policy for the namespace.

## Protecting another app

1. Add the host to the `/outpost.goauthentik.io` IngressRoute in that
   namespace's `authentik-forwardauth.yaml`.
2. Add to the app's IngressRoute route:

   ```yaml
   middlewares:
     - name: authentik-forwardauth
   ```

3. Commit; Flux applies it. The domain-level provider covers any host under
   `home.lab` - no per-app provider is needed.

If a hostname is not under `home.lab`, it needs its own provider (or a
`forward_single` provider) in the blueprint.

## Verification

```sh
kubectl -n authentik get pods,pvc,svc
kubectl -n flux-system get helmrelease -A          # Ready
kubectl -n authentik logs deploy/authentik-server | grep -i blueprint
curl -I http://grafana.home.lab                    # expect 302 to authentik
```

The first request to a protected page should redirect to the Authentik
login; after login the `authentik_proxy` cookie on `home.lab` keeps the
other pages logged in.

## Notes / limitations

- Forward auth is fail-closed: if Authentik is down, protected pages are
  unavailable until it recovers. Jellyfin and Seerr stay reachable.
- LAN admin pages are plain HTTP (LAN-trust model documented in the audit);
  credentials on those pages are only as protected as the LAN. Moving them
  to `websecure` with a private CA is a future improvement.
- The embedded outpost must have its `authentik_host` set to the public URL
  (Applications → Outposts → `authentik Embedded Outpost`). A fresh install
  sets it automatically from the URL used to open the admin UI.
- On RKE2, Traefik's CRD provider requires
  `providers.kubernetesCRD.allowExternalNameServices: true` (set in
  `kubernetes/infrastructure/traefik/helmchartconfig-rke2.yaml`) and the
  `kubernetes.io/ingress.class: traefik` annotation on every IngressRoute,
  because RKE2 injects `--providers.kubernetescrd.ingressClass=traefik`.
  `/outpost.goauthentik.io` must be routed on both `web` and `websecure`
  for hosts whose LAN pages use HTTPS.

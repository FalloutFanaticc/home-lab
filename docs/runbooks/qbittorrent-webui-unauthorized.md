# qBittorrent WebUI `Unauthorized` behind Traefik

## Symptom

- `http://qbittorrent.home.lab` loads, but login fails with `Unauthorized` in the browser (reported on laptop and phone).
- Direct/API checks show:
  - `POST /api/v2/auth/login` without `Origin`/`Referer` -> `204` and a `SID` cookie.
  - The cookie works (`GET /api/v2/app/version` -> `200`).
  - Same login with browser headers (`Origin: http://qbittorrent.home.lab`, `Referer: http://qbittorrent.home.lab/`) -> `401`.
  - Unauthenticated `/api/v2/app/version` -> `403`.

## Cause

qBittorrent 5.2.x validates browser `Origin`/`Referer` against the request `Host` header. The Traefik `IngressRoute` for qBittorrent had `passHostHeader: false`, so Traefik forwarded the backend Service address as `Host` instead of `qbittorrent.home.lab`. The Origin/Host mismatch triggered the 401.

## Fix

Set `passHostHeader: true` on the qBittorrent `IngressRoute` service:

```yaml
services:
  - name: qbittorrent
    port: 8080
    passHostHeader: true
```

Apply/reconcile the manifest (or patch live for immediate recovery, then commit the manifest so Flux does not revert it).

## Verification

```sh
# browser-style login (must return 204 + SID cookie)
curl -sS -D- -o /dev/null -X POST http://qbittorrent.home.lab/api/v2/auth/login \
  -H 'Origin: http://qbittorrent.home.lab' \
  -H 'Referer: http://qbittorrent.home.lab/' \
  --data 'username=<user>&password=<pass>'

# reuse the SID cookie (must return 200 and the version)
curl -sS -D- -o - http://qbittorrent.home.lab/api/v2/app/version \
  -H 'Origin: http://qbittorrent.home.lab' \
  -H 'Referer: http://qbittorrent.home.lab/' \
  -H 'Cookie: <SID cookie from login>'
```

## Notes

- Do not "fix" this by disabling qBittorrent host-header/CSRF protections unless you understand the exposure. The correct reverse-proxy fix is to forward the original Host.
- If the IngressRoute is re-applied from an old manifest with `passHostHeader: false`, the issue will return. Keep the manifest and live state aligned.
- The live fix was applied on 2026-12-11; repo manifest is `kubernetes/apps/media/downloader/ingressroute.yaml`.

## Reconciliation verification

- 2026-12-11: live IngressRoute patched to `passHostHeader: true`; browser-style login returned `204` and `/api/v2/app/version` returned `200 v5.2.3`.
- 2026-12-11: manifests committed as `97352b2`; Flux `apps` Kustomization reported `Applied revision: main@sha1:97352b2...` and the downloader Pod rolled successfully.
- `kubectl diff` against the committed Deployment, Services, and IngressRoute was clean after reconciliation.

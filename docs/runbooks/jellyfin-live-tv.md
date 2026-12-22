# Jellyfin Live TV on the new RKE2 cluster

Configured 2026-12-22 after the app-data migration. Jellyfin's restored
`livetv.xml` pointed at a dead tuner (`192.168.0.34:34400`) and had no usable
M3U URL, so the Live TV view was empty.

## Working procedure

Jellyfin 10.11 stores tuner/guide configuration in its **database**, so
editing `config/livetv.xml` on the PVC alone does not create channels. Use the
admin API (requires the admin password, held out of band):

```sh
# authenticate (returns AccessToken)
curl -s -X POST http://jellyfin.home.lab/Users/AuthenticateByName \
  -H 'Content-Type: application/json' \
  -H 'X-Emby-Authorization: MediaBrowser Client="curl", Device="shell", DeviceId="shell", Version="1"' \
  -d '{"Username":"admin","Pw":"<admin-password>"}'

# add the M3U tuner
curl -s -X POST -H "X-Emby-Token: $TOKEN" -H 'Content-Type: application/json' \
  http://jellyfin.home.lab/LiveTv/TunerHosts \
  -d '{"Type":"m3u","Url":"https://iptv-org.github.io/iptv/index.m3u","FriendlyName":"iptv-org","TunerCount":2,"AllowStreamSharing":true}'

# add the XMLTV guide (URL advertised in the M3U header)
curl -s -X POST -H "X-Emby-Token: $TOKEN" -H 'Content-Type: application/json' \
  'http://jellyfin.home.lab/LiveTv/ListingProviders?validateListings=false&validateLogin=false' \
  -d '{"Type":"xmltv","Path":"https://epg.kanya.io/us/guide.xml.gz","EnableAllTuners":true}'
```

The **Refresh Guide** scheduled task starts automatically; wait for it to
finish. GET `/LiveTv/TunerHosts` and `/LiveTv/ListingProviders` return empty
on 10.11 even after a successful POST — verify with `/LiveTv/Channels` instead.

## Validation

- `/LiveTv/Channels` → **11577 channels** (e.g. `&TV International`, `+MaisUm`).
- Guide refresh task ran; XMLTV provider registered.
- Many entries are geo-blocked or dead (the upstream playlist is a public
  aggregation); playback depends on the individual stream.

## Sports-only filter (2026-12-22)

The upstream playlist has ~11,577 channels across many categories. To keep
only sports, a filtered M3U (557 entries, `group-title="Sports"`) is served
in-cluster by `kubernetes/apps/media/sports-playlist/` at
`http://sports-playlist.media.svc.cluster.local/sports.m3u`, and the Jellyfin
M3U tuner was repointed to it via the admin API.

Jellyfin **never prunes orphaned Live TV channels** when a tuner changes —
the 11,577 old channels stayed in the database. The working cleanup
(backup first!) was:

1. Scale Jellyfin to 0.
2. Stop it, then on the worker node back up
   `data/jellyfin.db` (`/root/jellyfin-db-backup-<ts>/`).
3. With `sqlite3` on a workstation copy of the DB:
   `DELETE FROM BaseItems WHERE Type LIKE '%.LiveTv.%';`
   `DELETE FROM BaseItemProviders WHERE ItemId NOT IN (SELECT Id FROM BaseItems);`
   `VACUUM;` — then copy the DB back.
4. Clear `cache/xmltv`, `data/metadata/livetv`, `data/metadata/channels`,
   and `cache/*_channels`.
5. Scale Jellyfin back to 1 and trigger Refresh Guide.

Result: `/LiveTv/Channels` → **557 channels**, all sports
(e.g. `5Gold`, `5Live`, `30A Golf Kingdom`). Note that `DELETE /Items?Ids=…`
returns 401 for Live TV channel items — the DB purge is required.

## NFL channels on the phone app (2026-12-22)

Two problems surfaced:
1. **NFL Network** was plain HTTP (`http://23.237.104.27:8080/...`), which
   modern Android blocks as cleartext traffic → spinner.
2. **NFL Channel** (Pluto TV via `jmp2.uk`) is broken upstream: its variant
   URLs carry a ~3.3 KB JWT and Cloudflare returns **414 URI Too Long**,
   so no client can play it. It was replaced in the playlist with **ESPN 2
   (NFL)** from the same working host.

Fix: `kubernetes/apps/media/stream-proxy/` serves an allowlisted HTTPS proxy
at `https://stream.fanaticc.duckdns.org/<base64url-target>`. It adds CORS
headers and rewrites HLS playlist URLs (including `URI="..."` attributes) to
go through itself. Only `https://jmp2.uk/` and `http://23.237.104.27:8080/`
targets are permitted (it is not a general open proxy). The two NFL-related
M3U entries now point at this HTTPS endpoint.

Verified end-to-end: master playlist → variant playlist → media segment all
return 200 over HTTPS (NFL Network segment 5.2 MB, ESPN 2 segment 4.0 MB).
Both Jellyfin channel paths now start with
`https://stream.fanaticc.duckdns.org/...`, so the phone only talks HTTPS to
our own domain.

## LAN HTTPS for every app (2026-12-22)

HSTS (`includeSubDomains`) from Rancher/Vaultwarden forces browsers to HTTPS
for **every** `*.home.lab` name. Only Jellyfin, Rancher and Vaultwarden
originally had TLS routes, so all other LAN apps 404'd from browsers with a
cached HSTS policy. Fixed in `kubernetes/test-cluster/lan-tls/apps.yaml`:
11 additional websecure IngressRoutes using the self-signed `home-lab-tls`
wildcard cert. Verify with e.g.
`curl -sk --resolve sonarr.home.lab:443:192.168.0.80 https://sonarr.home.lab/`
→ 302/200. The routes must reference the actual Services (`qbittorrent`,
`slskd`), not the `downloader-stack` Deployment.

## Gotcha

Jellyfin failed to start after this change because the worker VM hit the
inotify watch limit (`The configured user limit (128) on the number of
inotify instances has been reached`). Fixed on worker with a persistent
sysctl drop-in `/etc/sysctl.d/99-jellyfin-inotify.conf`:
`fs.inotify.max_user_instances=1024`, `fs.inotify.max_user_watches=524288`.
No plaintext credentials are stored here; the admin password and API token
stay out of Git.

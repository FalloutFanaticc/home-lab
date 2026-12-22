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

## Gotcha

Jellyfin failed to start after this change because the worker VM hit the
inotify watch limit (`The configured user limit (128) on the number of
inotify instances has been reached`). Fixed on worker with a persistent
sysctl drop-in `/etc/sysctl.d/99-jellyfin-inotify.conf`:
`fs.inotify.max_user_instances=1024`, `fs.inotify.max_user_watches=524288`.
No plaintext credentials are stored here; the admin password and API token
stay out of Git.

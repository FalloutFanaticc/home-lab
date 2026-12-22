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

## Gotcha

Jellyfin failed to start after this change because the worker VM hit the
inotify watch limit (`The configured user limit (128) on the number of
inotify instances has been reached`). Fixed on worker with a persistent
sysctl drop-in `/etc/sysctl.d/99-jellyfin-inotify.conf`:
`fs.inotify.max_user_instances=1024`, `fs.inotify.max_user_watches=524288`.
No plaintext credentials are stored here; the admin password and API token
stay out of Git.

# Sports-only Live TV playlist

Jellyfin's Live TV was populated from the public iptv-org playlist, which has
~11,577 channels across all categories. To keep sports only, a filtered M3U
is served in-cluster at:

```
http://sports-playlist.media.svc.cluster.local/sports.m3u
```

The Jellyfin M3U tuner points at that URL (configured via the admin API —
see [Jellyfin Live TV](../../../docs/runbooks/jellyfin-live-tv.md)).

## Regenerating the playlist

The ConfigMap is a snapshot of the upstream list filtered to
`group-title="Sports"` (557 entries as of 2026-12-22). To refresh:

```sh
curl -s https://iptv-org.github.io/iptv/index.m3u -o /tmp/source.m3u
awk '/^#EXTM3U/{print;next} /^#EXTINF:/{keep=(tolower($0)~/group-title="[^"]*sports?/); buf=$0; next} /^http/{if(keep){print buf; print $0}; keep=0}' /tmp/source.m3u > /tmp/sports.m3u
# write /tmp/sports.m3u into configmap.yaml under data.sports.m3u (4-space indent)
kubectl -n media rollout restart deploy/sports-playlist
```

After the ConfigMap changes, refresh the guide in Jellyfin (the tuner re-reads
the M3U on the next Refresh Guide task or tuner refresh).

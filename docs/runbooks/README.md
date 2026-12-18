# Runbooks

Add operational procedures here before making production changes.

Required runbooks: first NixOS VM capture and migration, second VM agent join, Flux bootstrap and recovery, persistent storage provisioning, backup and restore, and cluster recovery.

## Available runbooks

- [Authentik SSO / forward auth](authentik.md) - public identity provider, protecting admin pages, Jellyfin exclusion.
- [qBittorrent WebUI `Unauthorized` behind Traefik](qbittorrent-webui-unauthorized.md) - browser login 401 caused by `passHostHeader: false` / Host-Origin mismatch.

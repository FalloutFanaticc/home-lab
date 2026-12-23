# Nextcloud

**Purpose:** the homelab Nextcloud, migrated from the old `alpine-nextcloud`
LXC (CT 105 on pve) into RKE2. The old container is kept stopped as rollback.

## Components

- `nextcloud` Deployment (`nextcloud:33.0.12-apache`), app code + `config/` on the
  `nextcloud-data` local-path PVC (`/var/www/html`).
- Data directory on the **3TB drive** (`/mnt/media/nextcloud` on pve,
  `192.168.0.35`) via a static NFS PV/PVC (`data-nfs.yaml`, NFSv3), mounted at
  `/data` with `NEXTCLOUD_DATA_DIR=/data`.
- `nextcloud-mariadb` Deployment + Service (database imported from CT 105’s
  MySQL).
- Web UI: `https://nextcloud.home.lab`, `https://nextcloud.homelab`,
  `https://nextcloud.fanaticc.duckdns.org`.

## Migration notes (from CT 105)

- Old instance: Nextcloud 33.0.7.1, MySQL, data at `/mnt/media/nextcloud`.
- DB dumped from CT 105 with `mysqldump --single-transaction --routines` and
  imported into `nextcloud-mariadb` (128 tables, users preserved).
- `config.php` was taken from CT 105 and adjusted: `datadirectory=/data`,
  `dbhost=nextcloud-mariadb`, `trusted_domains`, `trusted_proxies`,
  `apps_paths`, redis/memcache removed.
- The data was **not moved**: it stays on the 3TB drive. Only ownership was
  changed (`chown -R 33:33`) because the old container wrote as uid 103/gid 82
  and the new image runs as www-data (33).
- The app code directory was re-seeded from the 33 image (the old code was
  v30) and `occ upgrade` completed.

## NFS export (pve host)

`/etc/exports` on `192.168.0.35`:

```
/mnt/media/nextcloud 192.168.0.80(rw,sync,no_subtree_check,all_squash,anonuid=33,anongid=33) 192.168.0.81(...) 192.168.0.82(...)
```

NFSv3 is required: the NFSv4 pseudo-root is the `/mnt/media/kubernetes`
export (`fsid=0`), so `/mnt/media/nextcloud` is only reachable over v3.

## Secrets

SOPS-encrypted in `secret.yaml` (`NEXTCLOUD_DB_PASSWORD`,
`MYSQL_ROOT_PASSWORD`, ...). Never commit plaintext.

## Rollback

Old CT 105 still holds its own Nextcloud + DB; start it on pve
(`pct start 105`) if the cluster instance must be abandoned. Note the data
directory was `chown`ed to `33:33` for the new image; the old container runs
as uid 103, so `chown -R 103:82 /mnt/media/nextcloud` is needed first.

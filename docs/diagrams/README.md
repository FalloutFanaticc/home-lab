# Diagrams

Editable [draw.io](https://www.drawio.com) files mapping the homelab. Open them in the self-hosted editor at [`drawio.home.lab`](http://drawio.home.lab) (File → Open From → Device) or at <https://app.diagrams.net>. The `.drawio` files are plain XML, so they diff and merge like any other text file in Git.

| File | Definition | Use it for |
|---|---|---|
| [`cluster.drawio`](cluster.drawio) | Cluster architecture | Proxmox hosts, the three K3s VMs, etcd ring, edge, and NFS |
| [`applications.drawio`](applications.drawio) | Every running service by namespace | Quick overview of what runs where and which UIs are behind SSO |
| [`edge-identity.drawio`](edge-identity.drawio) | Request path | Internet/LAN → Traefik → forward auth → app, and which apps are excluded |
| [`media-pipeline.drawio`](media-pipeline.drawio) | Media data flow | Indexers → downloaders (VPN) → NFS media → managers → playback/transcode |
| [`storage-backup.drawio`](storage-backup.drawio) | Storage and backup | NFS vs local-path PVCs and the current backup limitations |

Keep these files free of credentials, public IPs, and other non-RFC1918 identifiers - the repository is public.

# CoreDNS (LAN resolver)

**Definition:** CoreDNS serving LAN DNS for `*.home.lab` / `*.homelab`, forwarding everything else upstream.
**Purpose:** parallel candidate to replace Pi-hole (192.168.0.42, CT 104 on grayson) for DNS. This does **not** provide Pi-hole ad blocking.

## Status

- Deployed as `coredns-lan` in namespace `coredns-lan`, pinned to the `control` node with `hostPort 53` (UDP/TCP). It listens on `192.168.0.80:53`.
- **Pi-hole remains the active DNS.** No DHCP/router/client DNS was changed.
- The Corefile resolves `*.home.lab`/`*.homelab` to `192.168.0.80` (control) and forwards other queries to `1.1.1.1`/`1.0.0.1`/`9.9.9.9`.

## Testing (no cutover)

```sh
dig @192.168.0.80 jellyfin.home.lab +short
dig @192.168.0.80 google.com +short
```

## Cutover (manual, later)

1. Verify answers match Pi-hole for the home.lab zone and general resolution.
2. Update router/DHCP DNS to `192.168.0.80` (or add as secondary), keep Pi-hole as fallback until confident.
3. Only after validation, stop/retire Pi-hole CT 104 on grayson.
4. Update Ansible `net_dns` / docs that reference `192.168.0.42`.

## Rollback

Point DNS clients back to `192.168.0.42` (Pi-hole). Remove the `test-apps-coredns-lan` Kustomization / scale the deployment to 0.

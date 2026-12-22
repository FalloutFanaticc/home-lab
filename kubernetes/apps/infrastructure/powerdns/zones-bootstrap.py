#!/usr/bin/env python3
"""Idempotently create/refresh the internal PowerDNS zones and records.

Zone data lives in the pdns-auth MariaDB backend, so it is not a Kubernetes
manifest. Run this script (from a machine that can reach the pdns-auth API)
whenever the records below change or the database is rebuilt.

Usage:
    export PDNS_API_URL=http://127.0.0.1:8081   # e.g. kubectl port-forward svc/pdns-auth 8081:8081
    export PDNS_API_KEY=...                    # secret key PDNS_API_KEY
    python3 zones-bootstrap.py
"""
import json
import os
import urllib.request

API = os.environ.get("PDNS_API_URL", "http://127.0.0.1:8081").rstrip("/")
KEY = os.environ["PDNS_API_KEY"]
BASE = f"{API}/api/v1/servers/localhost"
HDR = {"X-API-Key": KEY, "Content-Type": "application/json"}

GATEWAY = "192.168.0.80"
ZONES = {
    "home.lab.": [
        ("home.lab.", "A", [GATEWAY]),
        ("*.home.lab.", "A", [GATEWAY]),
        ("ns1.home.lab.", "A", [GATEWAY]),
        ("cockpit1.home.lab.", "A", ["192.168.0.80"]),
        ("cockpit2.home.lab.", "A", ["192.168.0.81"]),
        ("cockpit3.home.lab.", "A", ["192.168.0.82"]),
    ],
    "homelab.": [
        ("homelab.", "A", [GATEWAY]),
        ("*.homelab.", "A", [GATEWAY]),
        ("ns1.homelab.", "A", [GATEWAY]),
        ("cockpit1.homelab.", "A", ["192.168.0.80"]),
        ("cockpit2.homelab.", "A", ["192.168.0.81"]),
        ("cockpit3.homelab.", "A", ["192.168.0.82"]),
    ],
    # LAN-side override so https://jellyfin.fanaticc.duckdns.org works without
    # hairpin NAT; other names in the zone still resolve via upstream.
    "fanaticc.duckdns.org.": [
        ("fanaticc.duckdns.org.", "A", [GATEWAY]),
        ("jellyfin.fanaticc.duckdns.org.", "A", [GATEWAY]),
    ],
}


def req(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(BASE + path, data=data, headers=HDR, method=method)
    try:
        resp = urllib.request.urlopen(r, timeout=15)
        b = resp.read()
        return resp.status, (json.loads(b) if b else None)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()


def main():
    st, zones = req("GET", "/zones")
    existing = {z["name"] for z in zones} if isinstance(zones, list) else set()

    for zone, records in ZONES.items():
        if zone not in existing:
            st, out = req("POST", "/zones", {"name": zone, "kind": "Native", "masters": [], "nameservers": ["ns1.home.lab."]})
            print(f"create {zone}: {st}")
        rrsets = {}
        for name, rtype, contents in records:
            rrsets[(name, rtype)] = {
                "name": name,
                "type": rtype,
                "ttl": 300,
                "changetype": "REPLACE",
                "records": [{"content": c, "disabled": False} for c in contents],
            }
        st, out = req("PATCH", f"/zones/{zone}", {"rrsets": list(rrsets.values())})
        print(f"records {zone}: {st}")
        if st >= 300:
            raise SystemExit(f"failed to update {zone}: {out}")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Idempotently configure Technitium DNS zones/records and the allow list.

Technitium stores its config on a PVC, so this script is the reproducible
source of truth for the local zones (run it after a rebuild or on changes).

Usage:
    export TECHNITIUM_URL=http://127.0.0.1:5380   # e.g. kubectl port-forward svc/technitium 5380:5380
    export TECHNITIUM_PASSWORD=...               # Secret technitium-secrets
    python3 technitium-bootstrap.py
"""
import json
import os
import urllib.parse
import urllib.request

URL = os.environ.get("TECHNITIUM_URL", "http://127.0.0.1:5380").rstrip("/")
PASSWORD = os.environ["TECHNITIUM_PASSWORD"]

GATEWAY = "192.168.0.80"

# zone -> [(domain, type, value)]
ZONES = {
    "home.lab": [
        ("home.lab", "A", GATEWAY),
        ("*.home.lab", "A", GATEWAY),
        ("cockpit1.home.lab", "A", "192.168.0.80"),
        ("cockpit2.home.lab", "A", "192.168.0.81"),
        ("cockpit3.home.lab", "A", "192.168.0.82"),
    ],
    "homelab": [
        ("homelab", "A", GATEWAY),
        ("*.homelab", "A", GATEWAY),
        ("cockpit1.homelab", "A", "192.168.0.80"),
        ("cockpit2.homelab", "A", "192.168.0.81"),
        ("cockpit3.homelab", "A", "192.168.0.82"),
    ],
    # LAN override so the public Jellyfin name works without hairpin NAT.
    "fanaticc.duckdns.org": [
        ("fanaticc.duckdns.org", "A", GATEWAY),
        ("jellyfin.fanaticc.duckdns.org", "A", GATEWAY),
    ],
}

# Functional domains of the TikTok/Bytedance ecosystem that ad blocklists
# sometimes include; the allow list wins over the block list.
ALLOWED = [
    "tiktok.com", "tiktokv.com", "tiktokv.us", "tiktokv.eu", "tiktokcdn.com",
    "tiktokcdn-us.com", "ttwstatic.com", "ttlivecdn.com", "ttdns3.com",
    "muscdn.com", "snssdk.com", "isnssdk.com", "pstatp.com", "ibytedtos.com",
    "byteoversea.com", "bytedance.com", "bytelb.net", "byteimg.com", "bytedns.com",
]

TOKEN = None


def call(path, **params):
    qs = urllib.parse.urlencode(params)
    req = urllib.request.Request(
        f"{URL}{path}" + (f"?{qs}" if qs else ""),
        headers={"Authorization": f"Bearer {TOKEN}"},
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        data = json.loads(r.read())
    if data.get("status") != "ok":
        raise RuntimeError(f"{path} failed: {data}")
    return data


def login():
    global TOKEN
    qs = urllib.parse.urlencode({"user": "admin", "pass": PASSWORD})
    with urllib.request.urlopen(f"{URL}/api/user/login?{qs}", timeout=30) as r:
        data = json.loads(r.read())
    if data.get("status") != "ok":
        raise SystemExit(f"login failed: {data}")
    TOKEN = data["token"]


def zone_names():
    resp = call("/api/zones/list")["response"]
    zones = resp.get("zones") or []
    return {z["name"] if isinstance(z, dict) else z for z in zones}


def allowed_names():
    resp = call("/api/allowed/list")["response"]
    zones = resp.get("zones") or []
    return {z["name"] if isinstance(z, dict) else z for z in zones}


def main():
    login()

    existing = zone_names()
    for zone in ZONES:
        if zone in existing:
            print(f"zone exists: {zone}")
        else:
            call("/api/zones/create", zone=zone, type="Primary")
            print(f"zone created: {zone}")

    for zone, records in ZONES.items():
        for domain, rtype, value in records:
            params = {"domain": domain, "zone": zone, "type": rtype, "ttl": 300, "overwrite": "true"}
            if rtype == "A":
                params["ipAddress"] = value
            call("/api/zones/records/add", **params)
            print(f"record: {domain} {rtype} {value}")

    allowed = allowed_names()
    for domain in ALLOWED:
        if domain in allowed:
            continue
        call("/api/allowed/add", domain=domain)
        print(f"allowed: {domain}")


if __name__ == "__main__":
    main()

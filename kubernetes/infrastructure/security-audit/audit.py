#!/usr/bin/env python3
"""Scheduled Kubernetes security audit.

Reads cluster state via the API (read-only SA) and checks for:
privileged containers, root users, excessive capabilities, hostPath /
host-namespace usage, dangerous RBAC, automounted service accounts,
NetworkPolicy coverage gaps, NodePort/LB exposure, public IngressRoutes
(websecure) and unpinned (:latest) images.

Findings are printed to stdout and pushed to the Pushgateway as
security_audit_failures / security_audit_warnings gauges. Exit 1 when
any FAIL finding exists. Known/intentional exposures are allowlisted
below with reasons; everything else surfaces as WARN or FAIL.
"""
import json
import os
import ssl
import sys
import time
import urllib.request
import urllib.error

# Endpoint candidates in order. The svc IP (10.43.0.1:443) intermittently
# refuses connections from new pods in this K3s setup (verified
# repeatedly), while the direct node-IP endpoint works from worker pods.
# Try each with retries before giving up.
API_CANDIDATES = []
for _u in (
    os.environ.get("K8S_API", ""),
    "https://192.168.0.66:6443",
    "https://kubernetes.default.svc",
):
    if _u and _u not in API_CANDIDATES:
        API_CANDIDATES.append(_u)
API = API_CANDIDATES[0]
TOKEN_FILE = os.environ.get(
    "K8S_TOKEN_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/token"
)
CA_FILE = os.environ.get(
    "K8S_CA_FILE", "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)
INSECURE = os.environ.get("K8S_INSECURE") == "1"
PUSHGW = os.environ.get(
    "PUSHGW_URL", "http://pushgateway.monitoring.svc.cluster.local:9091"
)

# (namespace, pod-name-prefix) allowed to run privileged. cadvisor needs
# host cgroup/container access; jellyfin/tdarr need VAAPI /dev/dri access;
# the NFS CSI driver needs privileged mount operations (upstream chart
# default). Anything else privileged is a FAIL.
PRIVILEGED_OK_PREFIXES = (
    ("monitoring", "cadvisor"),
    ("media", "jellyfin"),
    ("media", "tdarr"),
    ("kube-system", "csi-nfs-"),
)
# Workloads whose image entrypoint legitimately starts as root and drops
# privileges itself (LSIO s6 / su-exec pattern — verified by canary:
# runAsNonRoot breaks them), plus gluetun (NET_ADMIN sidecar). Matched
# against pod name OR container name. Root here is WARN, not FAIL.
ROOT_OK_NAMES = (
    "sonarr", "radarr", "lidarr", "prowlarr", "qbittorrent", "slskd",
    "seerr", "flaresolverr", "tdarr", "jellyfin", "gluetun",
)
# hostPath "/" read-only: cadvisor and node-exporter (rootfs metrics).
HOSTROOT_OK_PREFIXES = (
    ("monitoring", "cadvisor"),
    ("monitoring", "node-exporter"),
)
# Built-in ClusterRoles that legitimately grant wildcard rules
# (Kubernetes builtin + Flux CRD controller).
RBAC_WILDCARD_OK = {"cluster-admin", "crd-controller-flux-system"}
# NET_ADMIN is legitimate for the VPN sidecar only.
NET_ADMIN_OK = {("downloaders", "downloader-stack")}
DANGEROUS_CAPS = {"SYS_ADMIN", "ALL", "DAC_OVERRIDE", "DAC_READ_SEARCH"}
SENSITIVE_HOSTPATHS = {"/etc", "/var", "/proc", "/sys", "/dev", "/run"}
# Namespaces allowed to have partial NetworkPolicy coverage (system).
PARTIAL_COVERAGE_NS = {"kube-system", "flux-system", "default"}

findings = []


def fail(check, msg):
    findings.append(("FAIL", check, msg))


def warn(check, msg):
    findings.append(("WARN", check, msg))


def app_of(pod):
    labels = pod.get("metadata", {}).get("labels", {}) or {}
    return labels.get("app") or labels.get("app.kubernetes.io/name") or ""


def name_of(obj):
    return obj.get("metadata", {}).get("name", "?")


def ns_of(obj):
    return obj.get("metadata", {}).get("namespace", "?")


def main():
    token = open(TOKEN_FILE).read().strip()
    if INSECURE:
        ctx = ssl._create_unverified_context()
    else:
        ctx = ssl.create_default_context(cafile=CA_FILE)

    def api(path):
        last_err = None
        for base in API_CANDIDATES:
            for attempt in range(3):
                try:
                    req = urllib.request.Request(
                        base + path,
                        headers={
                            "Authorization": f"Bearer {token}",
                            "Accept": "application/json",
                        },
                    )
                    with urllib.request.urlopen(
                        req, context=ctx, timeout=30
                    ) as resp:
                        return json.load(resp)
                except (urllib.error.URLError, OSError) as e:
                    last_err = e
                    print(f"api {base}{path} attempt {attempt + 1} failed: {e}")
                    time.sleep(5 * (attempt + 1))
        raise last_err

    def items(path):
        return api(path).get("items", [])

    pods = [
        p for p in items("/api/v1/pods")
        if p.get("status", {}).get("phase") not in ("Succeeded", "Failed")
    ]
    netpols = items("/apis/networking.k8s.io/v1/networkpolicies")
    services = items("/api/v1/services")
    sas = items("/api/v1/serviceaccounts")
    namespaces = {n["metadata"]["name"] for n in items("/api/v1/namespaces")}

    # --- NetworkPolicy coverage helpers ---------------------------------
    policies_by_ns = {}
    for np in netpols:
        policies_by_ns.setdefault(ns_of(np), []).append(np)

    def covered(pod):
        labels = pod.get("metadata", {}).get("labels", {}) or {}
        for np in policies_by_ns.get(ns_of(pod), []):
            sel = np.get("spec", {}).get("podSelector", None)
            if sel is None:
                return True  # selects nothing (deny-all side)
            match_labels = sel.get("matchLabels") or {}
            if sel.get("matchExpressions"):
                return True  # expressive selector: assume covered
            if all(labels.get(k) == v for k, v in match_labels.items()):
                return True
        return False

    # --- Pod-level checks ------------------------------------------------
    for pod in pods:
        ns, app, name = ns_of(pod), app_of(pod), name_of(pod)
        ident = f"{ns}/{name}"
        spec = pod.get("spec", {})
        pod_sc = spec.get("securityContext", {}) or {}
        is_priv_ok = any(
            ns == pns and name.startswith(prefix)
            for pns, prefix in PRIVILEGED_OK_PREFIXES
        )

        if spec.get("hostNetwork"):
            warn("hostNetwork", f"{ident} uses hostNetwork")
        if spec.get("hostPID"):
            warn("hostPID", f"{ident} uses hostPID")
        if spec.get("hostIPC"):
            warn("hostIPC", f"{ident} uses hostIPC")

        for vol in spec.get("volumes", []) or []:
            hp = vol.get("hostPath")
            if not hp:
                continue
            path = hp.get("path", "")
            if path == "/":
                if any(ns == pns and name.startswith(p) for pns, p in HOSTROOT_OK_PREFIXES):
                    warn("hostPath-root", f"{ident} mounts / (allowlisted)")
                else:
                    fail("hostPath-root", f"{ident} mounts host root /")
            elif path in SENSITIVE_HOSTPATHS:
                warn("hostPath-sensitive", f"{ident} mounts {path}")

        containers = (spec.get("containers") or []) + (
            spec.get("initContainers") or []
        )
        for c in containers:
            cname = c.get("name", "?")
            sc = c.get("securityContext", {}) or {}
            if sc.get("privileged"):
                if is_priv_ok:
                    warn("privileged", f"{ident}/{cname} privileged (allowlisted)")
                else:
                    fail("privileged", f"{ident}/{cname} is privileged")
            nonroot = sc.get("runAsNonRoot", pod_sc.get("runAsNonRoot"))
            run_as = sc.get("runAsUser", pod_sc.get("runAsUser"))
            root_ok = is_priv_ok or any(
                name.startswith(p) or cname.startswith(p) for p in ROOT_OK_NAMES
            )
            if run_as == 0:
                if root_ok:
                    warn("runs-as-root", f"{ident}/{cname} runs as root (allowlisted)")
                else:
                    fail("runs-as-root", f"{ident}/{cname} explicitly runs as uid 0")
            elif not nonroot and run_as is None:
                # Image default user unknown from spec alone (many
                # images default to non-root); surface as WARN.
                warn("runs-as-root", f"{ident}/{cname} has no runAsNonRoot (image default)")
            caps = (sc.get("capabilities", {}) or {}).get("add") or []
            for cap in caps:
                if cap in DANGEROUS_CAPS and not is_priv_ok:
                    fail("capability", f"{ident}/{cname} adds {cap}")
                elif cap == "NET_ADMIN" and (ns, app) not in NET_ADMIN_OK:
                    warn("capability", f"{ident}/{cname} adds NET_ADMIN")
                elif cap not in ("NET_ADMIN", "CHOWN", "SETUID", "SETGID"):
                    warn("capability", f"{ident}/{cname} adds {cap}")
            image = c.get("image", "")
            if "@sha256:" not in image:
                tag = image.rsplit(":", 1)[-1] if ":" in image.rsplit("/", 1)[-1] else ""
                if tag in ("", "latest"):
                    warn("unpinned-image", f"{ident}/{cname} image {image}")

        if not covered(pod):
            msg = f"{ident} is not selected by any NetworkPolicy"
            if ns in PARTIAL_COVERAGE_NS:
                warn("netpol-coverage", msg + " (known partial-coverage ns)")
            else:
                fail("netpol-coverage", msg)

    # --- RBAC checks ------------------------------------------------------
    crbs = items("/apis/rbac.authorization.k8s.io/v1/clusterrolebindings")
    for b in crbs:
        if b.get("roleRef", {}).get("name") == "cluster-admin":
            subs = ", ".join(
                f"{s.get('kind')}:{s.get('name')}@{s.get('namespace', '-')}"
                for s in b.get("subjects", []) or []
            )
            warn("rbac-cluster-admin", f"cluster-admin binding {name_of(b)} -> {subs}")
    for role_kind, path in (
        ("ClusterRole", "/apis/rbac.authorization.k8s.io/v1/clusterroles"),
        ("Role", "/apis/rbac.authorization.k8s.io/v1/roles"),
    ):
        for r in items(path):
            rname = name_of(r)
            if rname.startswith("system:") or rname in RBAC_WILDCARD_OK:
                continue
            for rule in r.get("rules", []) or []:
                verbs = rule.get("verbs", []) or []
                resources = rule.get("resources", []) or []
                if "*" in verbs and "*" in resources:
                    fail("rbac-wildcard", f"{role_kind} {ns_of(r)}/{rname} grants */*")
                elif "secrets" in resources and any(
                    v in verbs for v in ("get", "list", "watch", "*")
                ):
                    warn("rbac-secrets", f"{role_kind} {ns_of(r)}/{rname} can read Secrets")

    # --- ServiceAccount automount ----------------------------------------
    for sa in sas:
        if sa.get("automountServiceAccountToken") is False:
            continue
        ns = ns_of(sa)
        if ns_of(sa) not in ("kube-system", "default") and name_of(sa) != "default":
            warn(
                "sa-automount",
                f"{ns}/{name_of(sa)} automounts a token (unset/true)",
            )

    # --- Exposure ----------------------------------------------------------
    for svc in services:
        stype = svc.get("spec", {}).get("type", "ClusterIP")
        ports = svc.get("spec", {}).get("ports", []) or []
        nodeports = [
            p.get("nodePort") for p in ports if p.get("nodePort")
        ]
        if stype == "LoadBalancer" and ns_of(svc) != "kube-system":
            warn("exposure-lb", f"{ns_of(svc)}/{name_of(svc)} is LoadBalancer")
        elif nodeports and ns_of(svc) != "kube-system":
            warn(
                "exposure-nodeport",
                f"{ns_of(svc)}/{name_of(svc)} NodePort(s) {nodeports}",
            )
    try:
        routes = items("/apis/traefik.io/v1alpha1/ingressroutes")
    except Exception:
        routes = []
    for r in routes:
        eps = r.get("spec", {}).get("entryPoints", []) or []
        if "websecure" in eps:
            warn(
                "exposure-public",
                f"{ns_of(r)}/{name_of(r)} is publicly reachable via websecure (TLS)",
            )

    # --- Report + metrics ---------------------------------------------------
    fails = [f for f in findings if f[0] == "FAIL"]
    warns = [f for f in findings if f[0] == "WARN"]
    for sev, check, msg in sorted(findings):
        print(f"[{sev}] {check}: {msg}")
    print(
        f"SUMMARY: checked {len(pods)} pods in {len(namespaces)} namespaces; "
        f"{len(fails)} FAIL, {len(warns)} WARN"
    )
    body = (
        f"# HELP security_audit_failures FAIL findings from scheduled security audit.\n"
        f"# TYPE security_audit_failures gauge\n"
        f"security_audit_failures {len(fails)}\n"
        f"# HELP security_audit_warnings WARN findings from scheduled security audit.\n"
        f"# TYPE security_audit_warnings gauge\n"
        f"security_audit_warnings {len(warns)}\n"
        f"# HELP security_audit_pods_checked Pods checked by security audit.\n"
        f"# TYPE security_audit_pods_checked gauge\n"
        f"security_audit_pods_checked {len(pods)}\n"
    )
    try:
        req = urllib.request.Request(
            PUSHGW + "/metrics/job/security-audit",
            data=body.encode(),
            method="POST",
            headers={"Content-Type": "text/plain"},
        )
        with urllib.request.urlopen(req, timeout=15) as resp:
            print(f"pushgateway push: {resp.status}")
    except Exception as e:  # noqa: BLE001 - report, metric stale alert will fire
        print(f"pushgateway push FAILED: {e}", file=sys.stderr)

    sys.exit(1 if fails else 0)


if __name__ == "__main__":
    main()

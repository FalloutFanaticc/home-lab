from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import urllib.request, urllib.parse, base64, re

ALLOW = ("https://jmp2.uk/", "http://23.237.104.27:8080/")

def enc(u):
    return base64.urlsafe_b64encode(u.encode()).decode().rstrip("=")

def dec(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4)).decode()

class Proxy(BaseHTTPRequestHandler):
    def do_GET(self):
        token = self.path.lstrip("/").split("?")[0]
        try:
            target = dec(token)
        except Exception:
            self.send_error(400, "bad token"); return
        if not target.startswith(ALLOW):
            self.send_error(403, "host not allowed"); return
        try:
            req = urllib.request.Request(target, headers={"User-Agent": "Mozilla/5.0"})
            with urllib.request.urlopen(req, timeout=30) as r:
                data = r.read()
                ctype = r.headers.get("Content-Type", "")
        except Exception as e:
            self.send_error(502, str(e)[:200]); return
        if b"#EXTM3U" in data[:32]:
            out = []
            for line in data.decode(errors="replace").splitlines():
                if line.startswith("#") or not line.strip():
                    out.append(line)
                else:
                    out.append("/" + enc(urllib.parse.urljoin(target, line.strip())))
            data = "\n".join(out).encode()
        self.send_response(200)
        self.send_header("Content-Type", ctype or "application/vnd.apple.mpegurl")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, fmt, *args):
        pass

ThreadingHTTPServer(("0.0.0.0", 8080), Proxy).serve_forever()

"""Run against check.py's disposable setup database after the terminal tests."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from http.cookies import SimpleCookie
import json
import os
from pathlib import Path
import socket
import subprocess
import time


def check_sessions(app, cwd, env, sql, password, reset_password, operator_url):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    host = "admin.example.invalid"
    origin = "https://" + host
    base = "/api/v1/admin/sessions"
    login = "/api/v1/auth/login"
    email = sql("SELECT email FROM administrators;")
    account = {"email": email, "password": password.decode()}
    name = "__Host-adminport"
    settings = {**env, "ADMINPORT_ORIGIN": origin, "ADMINPORT_LISTEN": f"127.0.0.1:{port}"}
    key = cwd / "factor.key"
    key.write_bytes(os.urandom(32))
    key.chmod(0o600)
    settings["ADMINPORT_MFA_KEY_FILE"] = str(key)
    proc = subprocess.Popen([app, "serve"], cwd=cwd, env=settings,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def request(path, expected, token="", method="GET", data=None, change=None):
        headers = {"Host": host, "Content-Type": "application/json",
                   "Origin": origin, "X-AdminPort-Request": "1"}
        if token:
            headers["Cookie"] = name + "=" + token
        if change:
            headers.update(change)
        conn = HTTPConnection("127.0.0.1", port, timeout=10)
        try:
            conn.request(method, path, body=json.dumps(data) if data else None, headers=headers)
            response = conn.getresponse()
            result = response.read()
            if response.status != expected:
                raise RuntimeError(f"{method} {path.split('/')[-1]} expected {expected}, got {response.status}")
            return response.getheader("Set-Cookie"), result
        finally:
            conn.close()

    def sign_in(old=""):
        cookie, body = request(login, 204, old, "POST", account)
        item = SimpleCookie(cookie)[name]
        if (body or len(item.value) != 43 or item["domain"] or item["path"] != "/" or
                not item["httponly"] or not item["secure"] or item["samesite"] != "Strict"):
            raise RuntimeError("incorrect session cookie")
        return item.value

    try:
        for _ in range(100):
            try:
                request("/health", 200)
                break
            except ConnectionRefusedError:
                time.sleep(0.05)
        request("/login", 200)
        for change in [{"Origin": "https://sibling.example.invalid"}, {"Origin": ""},
                       {"X-AdminPort-Request": ""}, {"Host": "other.example.invalid"},
                       {"Sec-Fetch-Site": "same-site"}, {"Content-Type": "text/plain"}]:
            request(login, 403, method="POST", data=account, change=change)
        bad = {**account, "password": "wrong"}
        wrong = request(login, 401, method="POST", data=bad)
        request(login, 429, method="POST", data=bad)
        time.sleep(0.35)
        unknown = request(login, 401, method="POST", data={**account, "email": "unknown@example.invalid"})
        if wrong != unknown or wrong[0] is not None:
            raise RuntimeError("login allows account enumeration")
        time.sleep(0.6)
        old = sign_in()
        sql("REVOKE UPDATE ON admin_sessions FROM ap_runtime;")
        request(base, 503, old)
        sql("GRANT UPDATE ON admin_sessions TO ap_runtime;")
        request(base, 200, old)
        from sites import check_sites
        check_sites(request, old, sql)
        active = sign_in(old)
        if active == old:
            raise RuntimeError("session was not rotated")
        request(base, 401, old)
        request("/dashboard", 200, active)
        request("/dashboard", 303, old)
        request(base, 403, active, "DELETE", change={"Origin": "https://sibling.example.invalid"})
        request(base, 403, active, "DELETE", change={"X-AdminPort-Request": ""})
        request(base, 200, active)
        sql("UPDATE admin_sessions SET created_at=now()-interval '1 hour', "
            "last_seen_at=now()-interval '31 minutes' WHERE revoked_at IS NULL;")
        request(base, 401, active)
        active = sign_in()
        sql("UPDATE admin_sessions SET created_at=now()-interval '13 hours', "
            "expires_at=now()-interval '1 second' WHERE revoked_at IS NULL;")
        request(base, 401, active)
        oldest = sign_in()
        for _ in range(3):
            sign_in()
        with ThreadPoolExecutor(max_workers=2) as pool:
            current, other = list(pool.map(sign_in, ["", ""]))
        request(base, 401, oldest)
        devices = json.loads(request(base, 200, current)[1])
        if len(devices) != 5 or sum(d["current"] for d in devices) != 1:
            raise RuntimeError("invalid active device cap")
        other_id = next(d["id"] for d in json.loads(request(base, 200, other)[1]) if d["current"])
        request(base + "/" + other_id, 204, current, "DELETE")
        request(base, 401, other)
        cookie, _ = request(base + "/current", 204, current, "DELETE")
        if "Max-Age=0" not in cookie:
            raise RuntimeError("cookie not cleared")
        request(base, 401, current)
        first, second = sign_in(), sign_in()
        request(base, 204, first, "DELETE")
        request(base, 401, second)
        request(base, 401, first)
        if sql("SELECT count(*) FROM audit_logs WHERE action='login' AND NOT succeeded;") != "2":
            raise RuntimeError("failed login audit mismatch")
        if sql("SELECT count(*) FROM audit_logs WHERE action='session.revoked_all' AND succeeded;") != "1":
            raise RuntimeError("missing revocation audit")
        print("Login, throttling, rotation, CSRF, expiry, device cap and revocations passed.")
        if env.get("TEST_BROWSER") == "1":
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048",
                            "-keyout", "browser.key", "-out", "browser.crt",
                            "-days", "1", "-nodes", "-subj", "/CN=127.0.0.1"],
                           cwd=cwd, check=True, stderr=subprocess.DEVNULL)
            script = Path(__file__).resolve().parents[1] / "browser" / "sessions.cjs"
            subprocess.run(["node", script], cwd=cwd, check=True, timeout=90,
                           env={**env, "AP_TEST_EMAIL": email, "AP_TEST_PORT": str(port),
                                "AP_TEST_PASSWORD": password.decode()})
            print("HTTPS browser sign-in and logout passed.")
        from factors import check_factors
        check_factors(app, cwd, env, request, sign_in, account, sql, reset_password, operator_url)
    finally:
        proc.terminate()
        out, err = proc.communicate(timeout=15)
        if proc.returncode != 0 or any(secret in out + err for secret in (
                password, email.encode(), env["ADMINPORT_DATABASE_URL"].encode(), b"__Host-adminport")):
            raise RuntimeError("server shutdown or redaction failed")

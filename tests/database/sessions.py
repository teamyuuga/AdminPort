"""Run against check.py's disposable setup database after the terminal tests."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from http.cookies import SimpleCookie
import json
from datetime import datetime, timedelta, timezone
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
    settings = {**env, "GOMEMLIMIT": "96MiB", "GOMAXPROCS": "2",
                "ADMINPORT_ORIGIN": origin, "ADMINPORT_LISTEN": f"127.0.0.1:{port}"}
    key = cwd / "factor.key"
    key.write_bytes(os.urandom(32))
    key.chmod(0o600)
    settings["ADMINPORT_MFA_KEY_FILE"] = str(key)
    secrets = {password, email.encode(), env["ADMINPORT_DATABASE_URL"].encode(),
               b"__Host-adminport", key.read_bytes()}

    def start():
        return subprocess.Popen([app, "serve"], cwd=cwd, env=settings,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def stop(process):
        process.terminate()
        try:
            out, err = process.communicate(timeout=15)
        except subprocess.TimeoutExpired:
            process.kill()
            process.communicate()
            raise
        if process.returncode != 0 or any(secret in out + err for secret in secrets):
            raise RuntimeError("server shutdown or redaction failed")

    def memory(label, field):
        status = Path(f"/proc/{proc.pid}/status")
        if status.exists():
            line = next(row for row in status.read_text().splitlines() if row.startswith(field + ":"))
            print(f"AdminPort memory ({label}): {line.split()[1]} KiB", flush=True)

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
            cookie = response.getheader("Set-Cookie")
            if cookie:
                value = SimpleCookie(cookie)[name].value
                if value:
                    secrets.add(value.encode())
            return cookie, result
        finally:
            conn.close()

    def sign_in(old=""):
        cookie, body = request(login, 204, old, "POST", account)
        item = SimpleCookie(cookie)[name]
        if (body or len(item.value) != 43 or item["domain"] or item["path"] != "/" or
                not item["httponly"] or not item["secure"] or item["samesite"] != "Strict"):
            raise RuntimeError("incorrect session cookie")
        return item.value

    def ready():
        for _ in range(100):
            try:
                request("/health", 200)
                return
            except ConnectionRefusedError:
                time.sleep(0.05)
        raise RuntimeError("service failed to start")

    proc = start()
    try:
        ready()
        memory("startup RSS", "VmRSS")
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
        sql("REVOKE UPDATE ON admin_sessions FROM adminport;")
        request(base, 503, old)
        sql("GRANT UPDATE ON admin_sessions TO adminport;")
        request(base, 200, old)
        from sites import check_sites
        check_sites(request, old, sql)
        from collection import check_collection, seed_expired
        check_collection(request, old, sql, port)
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
        path = "/api/v1/admin/sites"
        fixture = dict(name="Restart", origins=["https://restart.example"],
                       visitor_days=60, event_days=90, session_days=120)
        user = sign_in()
        saved = json.loads(request(path, 201, user, "POST", fixture)[1])
        seed_expired(saved["id"], sql)
        request(base + "/current", 204, user, "DELETE")
        memory("peak through concurrent logins and site management", "VmHWM")
        stop(proc)
        proc = start()
        ready()
        for _ in range(40):
            if sql("""SELECT (SELECT count(*) FROM visitors) + (SELECT count(*) FROM analytics_sessions)
                      + (SELECT count(*) FROM events) + (SELECT count(*) FROM heatmap_daily)
                      + (SELECT count(*) FROM diagnostics_daily)""") == "0":
                break
            time.sleep(0.1)
        else:
            raise RuntimeError("analytics retention did not remove expired data")
        print("Analytics retention removed expired events, identities and sessions.")
        request(base, 401, user)
        user = sign_in()
        target = path + "/" + saved["id"]
        if json.loads(request(target, 200, user)[1]) != dict(fixture, id=saved["id"], tracking_mode="disabled"):
            raise RuntimeError("site settings lost on restart")
        date = datetime.now(timezone.utc).date()
        archived = f"/api/v1/admin/analytics?site={saved['id']}&from={date-timedelta(days=131)}&until={date-timedelta(days=128)}"
        old = json.loads(request(archived, 200, user)[1])
        assert old["includes_archived_counts"] and old["totals"] == {
            "sessions": 1, "recognized": 0, "returning": 0, "unidentified": 0, "page_views": 1, "interactions": 0
        }
        request(target, 204, user, "DELETE")
        print("Restart preserved site settings and logout.")
        from factors import check_factors
        check_factors(app, cwd, env, request, sign_in, account, sql, reset_password, operator_url, secrets)
        memory("peak after restart through MFA and recovery", "VmHWM")
        required = {"admin.init", "login", "session.revoked", "session.revoked_all",
                    "session.evicted", "site.create", "site.update", "site.delete",
                    "mfa.begin", "mfa.enroll", "mfa.challenge", "mfa.recovery", "report.export",
                    "operator.reset-password", "operator.reset-mfa", "operator.revoke-sessions",
                    "traffic.invite", "traffic.revoke", "traffic.reclassify"}
        success = set(sql("SELECT DISTINCT action FROM audit_logs WHERE succeeded").splitlines())
        failures = set(sql("SELECT DISTINCT action FROM audit_logs WHERE NOT succeeded").splitlines())
        if success != required or failures != {"login", "mfa.challenge", "mfa.enroll"}:
            raise RuntimeError("unexpected or missing audit events")
        audit = sql("SELECT row_to_json(a) FROM audit_logs a").encode()
        if any(secret in audit for secret in secrets):
            raise RuntimeError("sensitive data in audit records")
        print("Audit outcomes and full-row redaction passed.")
    finally:
        if proc.poll() is None:
            stop(proc)
        elif proc.returncode:
            raise RuntimeError("service exited unexpectedly")

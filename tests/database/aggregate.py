"""Test portfolio aggregate mode with a fresh synthetic site."""
from http.client import HTTPConnection
from http.cookies import SimpleCookie
import json
import socket
import subprocess
import time


def check_aggregate(app, cwd, env, sql, password):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    site = sql("INSERT INTO sites(name) VALUES ('Aggregate fixture') RETURNING id;").splitlines()[0]
    # ID comes from gen_random_uuid() in the disposable database.
    sql(f"INSERT INTO site_origins(site_id,origin) VALUES ('{site}','https://portfolio.example');")
    settings = {**env, "ADMINPORT_ORIGIN": "https://admin.example.invalid",
                "ADMINPORT_LISTEN": f"127.0.0.1:{port}", "ADMINPORT_AGGREGATE_SITE": site,
                "ADMINPORT_AGGREGATE_ACTIONS": "project-open-draftly"}
    proc = subprocess.Popen([app, "serve"], cwd=cwd, env=settings,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def req(path, status, method="GET", body=None, origin="https://admin.example.invalid", cookie=""):
        conn = HTTPConnection("127.0.0.1", port, timeout=10)
        try:
            conn.request(method, path, None if body is None else json.dumps(body), {
                "Host": "admin.example.invalid", "Origin": origin,
                "Content-Type": "application/json", "X-AdminPort-Request": "1", "Cookie": cookie,
            })
            response = conn.getresponse()
            payload = response.read()
            assert response.status == status, (path, method, response.status, status)
            if path.startswith("/api/v2/count") and status == 204:
                assert response.getheader("Access-Control-Allow-Origin") == origin
            return payload, response.getheader("Set-Cookie")
        finally:
            conn.close()

    try:
        for _ in range(100):
            try:
                req("/health", 200)
                break
            except ConnectionRefusedError:
                if proc.poll() is not None:
                    raise RuntimeError("aggregate mode did not start")
                time.sleep(0.05)
        report = "/api/v2/admin/aggregate?days=7"
        req(report, 401)
        email = sql("SELECT email FROM administrators")
        _, raw = req("/api/v1/auth/login", 204, "POST", {
            "email": email, "password": password.decode(),
        })
        cookie = "__Host-adminport=" + SimpleCookie(raw)["__Host-adminport"].value
        req("/api/v1/admin/mfa/begin", 404, "POST", {}, cookie=cookie)
        req("/api/v1/collect", 404)
        campaign = json.loads(req("/api/v2/admin/campaigns", 201, "POST", {
            "label": "Example company", "source": "linkedin", "medium": "dm",
        }, cookie=cookie)[0])["code"]
        endpoint = "/api/v2/count?site=" + site
        portfolio = "https://portfolio.example"
        req(endpoint, 204, "OPTIONS", origin=portfolio)
        req(endpoint, 403, "POST", {"kind": "pageview"}, origin="https://outside.example")
        req(endpoint, 400, "POST", {"kind": "pageview", "visitor_id": "private"}, origin=portfolio)
        req(endpoint, 204, "POST", {"kind": "pageview", "campaign": campaign}, origin=portfolio)
        req(endpoint, 204, "POST", {"kind": "click", "label": "project-open-draftly"}, origin=portfolio)
        data = json.loads(req(report, 200, cookie=cookie)[0])
        assert data["pageviews"] == 1 and data["timeline"][0]["total"] == 1
        assert data["clicks"] == [{"label": "project-open-draftly", "total": 1}]
        assert data["campaigns"][0]["total"] == 1 and data["campaigns"][0]["first"]
        assert sql("SELECT count(*) FROM visitors; SELECT count(*) FROM analytics_sessions;") == "0\n0"
        print("Aggregate mode verified with exact origins, campaign counts and no visitor rows.")
    finally:
        proc.terminate()
        logs = b"".join(proc.communicate(timeout=15))
        if proc.returncode != 0 or password in logs:
            raise RuntimeError("aggregate service shutdown or redaction failed")
        sql(f"DELETE FROM sites WHERE id='{site}';")

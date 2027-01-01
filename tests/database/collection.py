"""Exercise the public collection API using two synthetic sites."""
import json
from datetime import datetime, timedelta, timezone
from uuid import uuid4


def check_collection(request, cookie, sql, port):
    from http.client import HTTPConnection

    def uid():
        return str(uuid4())

    def collect(site, origin, status, data=None, method="POST"):
        conn = HTTPConnection("127.0.0.1", port, timeout=10)
        try:
            conn.request(method, "/api/v1/collect?site=" + site,
                         None if data is None else json.dumps(data),
                         {"Origin": origin, "Content-Type": "application/json"})
            result = conn.getresponse()
            body = result.read()
            assert result.status == status, (method, result.status, status)
            if status in (200, 204):
                assert result.getheader("Access-Control-Allow-Origin") == origin
            return body
        finally:
            conn.close()

    base = "/api/v1/admin/sites"
    origin = "https://tracker.example"
    first = dict(name="Collector", origins=[origin], visitor_days=7, event_days=7, session_days=14)
    a, b = [json.loads(request(base, 201, cookie, "POST", first)[1])["id"] for _ in range(2)]
    event = dict(id=uid(), name="page_view", path="/", at=datetime.now(timezone.utc).isoformat())
    anonymous = dict(session=uid(), events=[event])
    collect(a, origin, 204, method="OPTIONS")
    assert json.loads(collect(a, origin, 200, method="GET"))["mode"] == "disabled"
    collect(a, origin, 403, anonymous)
    collect(a, "https://other.example", 403, anonymous)
    request(base + "/" + a, 200, cookie, "PUT", dict(first, tracking_mode="session"))
    collect(a, origin, 400, dict(anonymous, events=[dict(event, path="/?email=private")]))
    collect(a, origin, 400, dict(anonymous, events=[dict(event, at=(datetime.now(timezone.utc) -
                                                                    timedelta(hours=1)).isoformat())]))
    collect(a, origin, 400, dict(anonymous, events=[dict(event, password="private")]))
    collect(a, origin, 204, anonymous)
    collect(a, origin, 204, dict(anonymous, session=uid()))
    assert sql("SELECT count(*) FROM events; SELECT count(*) FROM analytics_sessions;") == "1\n1"
    collect(b, origin, 403, anonymous)
    request(base + "/" + a, 200, cookie, "PUT", dict(first, tracking_mode="consent"))
    visitor = uid()
    linked = dict(session=uid(), visitor=visitor, consent=True, events=[dict(event, id=uid())])
    collect(a, origin, 403, anonymous)
    collect(a, origin, 204, linked)
    collect(a, origin, 204, dict(linked, session=uid(), events=[dict(event, id=uid())]))
    assert sql("SELECT visit_kind FROM analytics_sessions ORDER BY visit_kind") == "first\nreturning\nunidentified"
    collect(a, origin, 204, dict(withdraw=True, visitor=visitor))
    assert sql("SELECT count(*) FROM visitors; SELECT count(*) FROM analytics_sessions WHERE closed_at IS NOT NULL;") == "0\n2"
    collect(a, origin, 403, dict(linked, session=uid(), events=[dict(event, id=uid())]))
    request(base + "/" + a, 204, cookie, "DELETE")
    request(base + "/" + b, 204, cookie, "DELETE")
    assert sql("SELECT count(*) FROM events; SELECT count(*) FROM withdrawn_visitors;") == "0\n0"
    print("Collection consent, CORS, replay, withdrawal and site isolation passed.")

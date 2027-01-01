"""Exercise the public collection API using two synthetic sites."""
import json
import secrets
from datetime import datetime, timedelta, timezone
from concurrent.futures import ThreadPoolExecutor
from time import perf_counter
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
    earlier = datetime.now(timezone.utc) - timedelta(minutes=2)
    interaction = dict(id=uid(), name="interaction", label="project-open", path="/",
                       at=earlier.isoformat())
    collect(a, origin, 204, dict(anonymous, events=[event, interaction]))
    collect(a, origin, 204, dict(anonymous, session=uid()))
    assert sql("SELECT count(*) FROM events; SELECT count(*) FROM analytics_sessions;") == "2\n1"
    assert sql("SELECT name FROM events ORDER BY occurred_at") == "interaction\npage_view"
    collect(b, origin, 403, anonymous)
    request(base + "/" + a, 200, cookie, "PUT", dict(first, tracking_mode="consent"))
    visitor = uid()
    linked = dict(session=uid(), visitor=visitor, consent=True, events=[dict(event, id=uid())])
    collect(a, origin, 403, anonymous)
    collect(a, origin, 204, linked)
    collect(a, origin, 204, dict(linked, session=uid(), events=[dict(event, id=uid())]))
    assert sql("SELECT visit_kind FROM analytics_sessions ORDER BY visit_kind") == "first\nreturning\nunidentified"
    day = datetime.now(timezone.utc).date()
    from_day = day - timedelta(days=1)
    until = day + timedelta(days=1)
    report = f"/api/v1/admin/analytics?site={a}&from={from_day}&until={until}"
    request(report, 401)
    totals = json.loads(request(report, 200, cookie)[1])["totals"]
    assert totals == dict(sessions=3, recognized=1, returning=1, unidentified=1,
                          page_views=3, interactions=1)
    assert json.loads(request(report.replace(a, b), 200, cookie)[1])["totals"]["sessions"] == 0
    assert b"total,recognized browsers,1" in request(report + "&format=csv", 200, cookie)[1]
    request(report.replace(str(until), str(from_day)), 400, cookie)
    observation = dict(event, name="heatmap", label="click", zone="projects", x=3, y=7, layout="wide")
    performance = dict(event, name="diagnostic", label="navigation", value=1350)
    collect(a, origin, 400, dict(linked, events=[dict(observation, id=uid(), x=12)]))
    collect(a, origin, 400, dict(linked, events=[dict(performance, id=uid(), message="private")]))
    samples = [dict(observation, id=uid()) for _ in range(5)]
    samples += [dict(performance, id=uid()), dict(event, id=uid(), name="diagnostic", label="script-error")]
    collect(a, origin, 204, dict(linked, events=samples))
    collect(a, origin, 204, dict(linked, events=samples))
    observations = (f"/api/v1/admin/observations?site={a}&from={from_day}&until={until}"
                    "&kind=click&layout=wide&path=/&zone=projects")
    request(observations, 401)
    measured = json.loads(request(observations, 200, cookie)[1])
    assert measured["cells"] == [dict(x=3, y=7, count=5)]
    assert measured["metrics"] == [dict(metric="navigation", mean=1350, samples=1),
                                   dict(metric="script-error", mean=0, samples=1)]
    assert json.loads(request(observations.replace(a,b), 200, cookie)[1]) == dict(cells=[], metrics=[])
    for kind in ("scroll", "attention", "dead-click", "repeat-click"):
        sample = dict(observation, label=kind, x=0, y=4)
        collect(a, origin, 204, dict(linked, events=[dict(sample,id=uid()) for _ in range(5)]))
        measured = json.loads(request(observations.replace("kind=click","kind="+kind), 200,cookie)[1])
        assert measured["cells"] == [dict(x=0,y=4,count=5)]
    started = perf_counter()
    # Interleave reporting with accepted duplicate batches. This exercises
    # the production pool and consent checks without adding visit counts.
    def retry_reports(index):
        if index % 2:
            return request(observations, 200, cookie)[1]
        return collect(a, origin, 204, dict(linked, events=samples))
    with ThreadPoolExecutor(max_workers=2) as pool:
        list(pool.map(retry_reports, range(20)))
    print(f"Concurrent observation replay and reporting probe: {perf_counter()-started:.3f}s")
    collect(a, origin, 204, dict(withdraw=True, visitor=visitor))
    assert json.loads(request(report, 200, cookie)[1])["totals"]["recognized"] == 0
    assert sql("SELECT count(*) FROM visitors; SELECT count(*) FROM analytics_sessions WHERE closed_at IS NOT NULL;") == "0\n2"
    collect(a, origin, 403, dict(linked, session=uid(), events=[dict(event, id=uid())]))
    exclusion = "/api/v1/admin/traffic?site=" + a
    invitation = json.loads(request(exclusion, 201, cookie, "POST", {"kind": "internal"})[1])
    device = secrets.token_urlsafe(32)
    assert invitation["invite"] not in request(exclusion, 200, cookie)[1].decode()
    collect(b, origin, 403, dict(invite=invitation["invite"], device=device))
    collect(a, origin, 204, dict(invite=invitation["invite"], device=device))
    collect(a, origin, 403, dict(invite=invitation["invite"], device=secrets.token_urlsafe(32)))
    tester = dict(linked, device=device, visitor=uid(), session=uid(), events=[dict(event, id=uid())])
    collect(a, origin, 204, tester)
    assert json.loads(request(report, 200, cookie)[1])["totals"]["sessions"] == 3
    journeys = f"/api/v1/admin/journeys?site={a}&traffic=internal"
    assert json.loads(request(journeys, 200, cookie)[1])[0]["id"] == tester["session"]
    assert json.loads(request(journeys + "&session=" + tester["session"], 200, cookie)[1])["events"][0]["name"] == "page_view"
    request(journeys.replace(a, b) + "&session=" + tester["session"], 404, cookie)
    assert json.loads(request(journeys + "&session=" + tester["session"], 200, cookie,
                              "PATCH", {"traffic": "owner"})[1])["changed"] == 1
    assert json.loads(request(journeys, 200, cookie)[1]) == []
    request(exclusion + "&id=" + invitation["id"], 204, cookie, "DELETE")
    collect(a, origin, 409, dict(tester, events=[dict(event, id=uid())]))
    request(base + "/" + a, 204, cookie, "DELETE")
    request(base + "/" + b, 204, cookie, "DELETE")
    assert sql("SELECT count(*) FROM events; SELECT count(*) FROM withdrawn_visitors;") == "0\n0"
    assert sql("SELECT count(*) FROM heatmap_daily; SELECT count(*) FROM diagnostics_daily;") == "0\n0"
    print("Collection consent, replay, withdrawal, site isolation, and device exclusion passed.")


def seed_expired(site, sql):
    # This UUID was allocated by the disposable test database.
    sql(f"""
        WITH old_visitor AS (
          INSERT INTO visitors(site_id, token_digest, consented_at, expires_at)
          VALUES('{site}', decode(repeat('01',32),'hex'),
                 now()-interval '400 days',now()-interval '200 days')
          RETURNING id
        ), old_session AS (
          INSERT INTO analytics_sessions(site_id,visitor_id,visit_kind,started_at,last_active_at)
          SELECT '{site}',id,'first',now()-interval '400 days',now()-interval '400 days'
          FROM old_visitor RETURNING id
        )
        INSERT INTO events(site_id,event_id,session_id,occurred_at,name,page_path)
        SELECT '{site}',gen_random_uuid(),id,now()-interval '400 days','page_view','/' FROM old_session;
        INSERT INTO heatmap_daily(site_id,day,page_path,label,layout,kind,x,y,samples)
        VALUES('{site}',current_date-31,'/','projects','wide','click',1,1,5);
        INSERT INTO diagnostics_daily(site_id,day,metric,samples,total)
        VALUES('{site}',current_date-31,'navigation',1,2000);
    """)

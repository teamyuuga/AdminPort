"""Run through the authenticated HTTP test fixture."""
import json


def check_sites(request, cookie, sql):
    path = "/api/v1/admin/sites"
    first = dict(name="First", origins=["https://A.example:443/"],
                 visitor_days=180, event_days=90, session_days=365)
    second = dict(first, name="Second", origins=["https://b.example"])
    request(path, 401)
    request(path, 403, cookie, "POST", first, {"Origin": "https://other.example"})
    for invalid in [dict(origins=["https://*.example"]), dict(event_days=366),
                    dict(tracking_mode="session"), dict(origins=[])]:
        request(path, 400, cookie, "POST", {**first, **invalid})
    a, b = [json.loads(request(path, 201, cookie, "POST", site)[1])
            for site in (first, second)]
    assert a["origins"] == ["https://a.example"] and a["tracking_mode"] == "disabled"
    assert len(json.loads(request(path, 200, cookie)[1])) == 2
    target = path + "/" + a["id"]
    update = dict(first, tracking_mode="consent", visitor_days=60,
                  origins=["https://www.a.example"])
    sql("ALTER TABLE audit_logs ADD CONSTRAINT fail_site CHECK (action <> 'site.update');")
    request(target, 503, cookie, "PUT", update)
    assert json.loads(request(target, 200, cookie)[1]) == a
    sql("ALTER TABLE audit_logs DROP CONSTRAINT fail_site;")
    request(target, 200, cookie, "PUT", update)
    assert json.loads(request(target, 200, cookie)[1]) == dict(update, id=a["id"])
    request(target, 204, cookie, "DELETE")
    request(target, 404, cookie)
    assert json.loads(request(path, 200, cookie)[1]) == [b]
    assert sql("SELECT count(*) FROM audit_logs WHERE action LIKE 'site.%' AND succeeded") == '4'
    request(path + "/" + b["id"], 204, cookie, "DELETE")

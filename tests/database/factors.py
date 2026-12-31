"""Synthetic second-factor and CLI recovery checks for the temporary cluster."""
import base64
from concurrent.futures import ThreadPoolExecutor
import hmac
from http.cookies import SimpleCookie
import json
import subprocess
import time


def authenticator(secret, step):
    digest = hmac.digest(base64.b32decode(secret), step.to_bytes(8, "big"), "sha1")
    offset = digest[-1] & 15
    value = int.from_bytes(digest[offset:offset + 4], "big") & 0x7fffffff
    return f"{value % 1000000:06d}"


def check_factors(app, cwd, env, request, sign_in, account, sql, reset_password):
    def operator(command, allow=True):
        settings = env.copy()
        if allow:
            settings["ADMINPORT_OPERATOR_DATABASE_URL"] = env["ADMINPORT_DATABASE_URL"]
        result = subprocess.run([app, "admin", command], cwd=cwd, env=settings,
                                capture_output=True, timeout=20)
        if result.returncode != (0 if allow else 1) or b"postgres://" in result.stdout + result.stderr:
            raise RuntimeError("unexpected operator result")

    login = "/api/v1/auth/login"
    sessions = "/api/v1/admin/sessions"
    mfa = "/api/v1/admin/mfa"
    user = sign_in()
    sibling = sign_in()
    operator("revoke-sessions", allow=False)
    start = json.loads(request(mfa + "/begin", 200, user, "POST",
                               {"password": account["password"]})[1])
    secret = start["secret"]
    step = int(time.time()) // 30
    confirmation = {"ticket": start["ticket"], "code": authenticator(secret, step)}
    request(mfa + "/confirm", 400, sibling, "POST", confirmation)
    request(mfa + "/confirm", 400, user, "POST", {**confirmation, "code": "invalid"})
    codes = json.loads(request(mfa + "/confirm", 200, user, "POST", confirmation)[1])
    if len(set(codes)) != 10 or any(len(code) != 26 for code in codes):
        raise RuntimeError("invalid recovery code set")
    if sql("SELECT octet_length(totp_ciphertext) > 20 FROM administrators;") != "t":
        raise RuntimeError("missing protected factor")
    if sql("SELECT count(*) FROM recovery_codes WHERE octet_length(code_digest)=32;") != "10":
        raise RuntimeError("missing recovery digests")
    request(sessions, 401, user)
    request(sessions, 401, sibling)
    if request(login, 401, method="POST", data=account)[1] != b'{"error":"factor_required"}':
        raise RuntimeError("expected a challenge")
    request(login, 401, method="POST", data={**account, "code": confirmation["code"]})
    time.sleep(0.4)
    valid = {**account, "code": authenticator(secret, step + 1)}
    cookie = request(login, 204, method="POST", data=valid)[0]
    active = SimpleCookie(cookie)["__Host-adminport"].value
    request(login, 401, method="POST", data=valid)
    time.sleep(0.4)

    def recover():
        try:
            return request(login, 204, method="POST", data={**account, "code": codes[0]})[0]
        except RuntimeError as error:
            if "expected 204, got 401" in str(error):
                return None
            raise

    with ThreadPoolExecutor(max_workers=2) as pool:
        futures = [pool.submit(recover) for _ in range(2)]
        winners = [cookie for job in futures if (cookie := job.result())]
    if len(winners) != 1 or sql("SELECT count(*) FROM recovery_codes WHERE used_at IS NOT NULL;") != "1":
        raise RuntimeError("recovery code was not consumed exactly once")
    request(sessions, 401, active)
    recovered = SimpleCookie(winners[0])["__Host-adminport"].value
    request(sessions, 200, recovered)
    operator("reset-mfa")
    request(sessions, 401, recovered)
    if sql("SELECT count(*) FROM recovery_codes;") != "0":
        raise RuntimeError("operator reset left recovery codes")
    time.sleep(0.4)
    active = sign_in()
    operator("revoke-sessions")
    request(sessions, 401, active)
    active = sign_in()
    reset_password()
    request(sessions, 401, active)
    request(login, 401, method="POST", data=account)
    time.sleep(0.4)
    request(login, 204, method="POST", data={**account, "password": account["password"] + "-changed"})
    audit = sql("SELECT action FROM audit_logs;")
    if any(value in audit for value in [secret, *codes, active, account["password"]]):
        raise RuntimeError("secrets in audit data")
    print("MFA enrollment, challenges, replay prevention, recovery and operator commands passed.")

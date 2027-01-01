"""Exercise the real CLI only from check.py's isolated POSIX cluster."""
from concurrent.futures import ThreadPoolExecutor
import os
import pty
import secrets
import select
import signal
import subprocess
import termios
import threading
import time


def check_init(app, cwd, env, url, psql, port, db_password):
    password = secrets.token_hex(16).encode()

    def sql(statement):
        result = subprocess.run(
            [psql, "-X", "-w", "-At", "-v", "ON_ERROR_STOP=1",
             "-h", "127.0.0.1", "-p", port, "-U", "ap_test", "-d", "init_test"],
            input=statement, text=True, capture_output=True, check=True,
            env={**env, "PGPASSWORD": db_password},
        )
        return result.stdout.strip()

    def attempt(email, expected, confirm=None, barrier=None, connection=url, interrupt=False,
                reset=False):
        master, slave = pty.openpty()
        transcript = bytearray()
        deadline = time.monotonic() + 30

        def receive():
            if time.monotonic() >= deadline:
                raise TimeoutError("initialization did not finish")
            if select.select([master], [], [], 0.05)[0]:
                transcript.extend(os.read(master, 4096))

        def send(prompt, value, hidden=False):
            while not transcript.endswith(prompt):
                if proc.poll() is not None:
                    raise RuntimeError("unexpected exit before terminal prompt")
                receive()
            if hidden:
                while termios.tcgetattr(slave)[3] & termios.ECHO:
                    if time.monotonic() >= deadline:
                        raise RuntimeError("password prompt left terminal echo enabled")
                    time.sleep(0.01)
            if value is not None:
                os.write(master, value + b"\n")

        try:
            command = [app, "admin", "reset-password"] if reset else [app, "init"]
            key = "ADMINPORT_OPERATOR_DATABASE_URL" if reset else "ADMINPORT_DATABASE_URL"
            proc = subprocess.Popen(
                command, cwd=cwd, stdin=slave, stdout=slave, stderr=slave,
                env={**env, key: connection},
            )
            try:
                if not reset:
                    send(b"Administrator email: ", email)
                if interrupt:
                    send(b"Password: ", None, hidden=True)
                    proc.send_signal(signal.SIGINT)
                    if proc.wait(timeout=5) != 130 or not termios.tcgetattr(slave)[3] & termios.ECHO:
                        raise RuntimeError("interrupt did not restore terminal echo")
                    return
                chosen = password + b"-changed" if reset else password
                send(b"Password: ", chosen, hidden=True)
                if barrier:
                    barrier.wait(timeout=10)
                send(b"Confirm password: ", confirm or chosen, hidden=True)
                while proc.poll() is None:
                    receive()
                while select.select([master], [], [], 0)[0]:
                    receive()
                if any(x in transcript for x in (password, db_password.encode(), b"postgres://",
                                                 b"$argon2id$", b"ap_test")):
                    raise RuntimeError("sensitive information appeared on the terminal")
                for message, code in expected.items():
                    if proc.returncode == code and message in transcript:
                        return code
                raise RuntimeError("unexpected initialization result")
            finally:
                if proc.poll() is None:
                    proc.kill()
                proc.wait()
        finally:
            os.close(master)
            os.close(slave)

    blocked = subprocess.run([app, "init"], cwd=cwd, input=password, capture_output=True,
                             env={**env, "ADMINPORT_DATABASE_URL": url}, timeout=10)
    if blocked.returncode != 1 or b"interactive terminal" not in blocked.stderr:
        raise RuntimeError("non-interactive setup was not rejected")
    email = b"operator@example.invalid"
    attempt(email, {}, interrupt=True)
    attempt(email, {b"passwords do not match": 1}, confirm=password + b"x")
    attempt(email, {b"database connection failed": 1},
            connection=url.replace(db_password, db_password + "bad"))
    sql("ALTER TABLE audit_logs ADD CONSTRAINT reject_init CHECK (action <> 'admin.init');")
    attempt(email, {b"administrator setup failed": 1})
    if sql("SELECT count(*) FROM administrators;") != "0":
        raise RuntimeError("failed audit insert left an administrator")
    sql("ALTER TABLE audit_logs DROP CONSTRAINT reject_init;")
    race = threading.Barrier(2)
    results = {b"administrator created": 0, b"an administrator already exists": 1}
    with ThreadPoolExecutor(max_workers=2) as pool:
        futures = [pool.submit(attempt, address, results, barrier=race)
                   for address in (email, b"second@example.invalid")]
        if sorted(job.result() for job in futures) != [0, 1]:
            raise RuntimeError("concurrent initialization did not produce one winner")
    attempt(email, {b"an administrator already exists": 1})
    if sql("""SELECT count(*), bool_and(password_hash LIKE '$argon2id$v=19$%')
              FROM administrators;
              SELECT count(*), bool_and(action='admin.init' AND succeeded AND target_id IS NULL)
              FROM audit_logs;""").splitlines() != ["1|t", "1|t"]:
        raise RuntimeError("expected a single hashed account and one clean audit record")
    print("Terminal, redaction, atomicity and concurrent initialization passed.")
    from sessions import check_sessions
    def reset_password():
        attempt(email, {b"all sessions revoked": 0}, reset=True)
    runtime_password = secrets.token_hex(24)
    sql(f"""
        CREATE ROLE ap_runtime LOGIN PASSWORD '{runtime_password}';
        GRANT SELECT, UPDATE(totp_ciphertext,totp_last_step) ON administrators TO ap_runtime;
        GRANT SELECT, INSERT, UPDATE ON admin_sessions TO ap_runtime;
        GRANT SELECT, INSERT, UPDATE, DELETE ON recovery_codes, sites, site_origins TO ap_runtime;
        GRANT INSERT ON audit_logs TO ap_runtime;
    """)
    runtime = url.replace(f"ap_test:{db_password}@", f"ap_runtime:{runtime_password}@")
    if runtime == url:
        raise RuntimeError("runtime role not configured")
    check_sessions(app, cwd, {**env, "ADMINPORT_DATABASE_URL": runtime},
                   sql, password, reset_password, url)

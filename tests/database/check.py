"""Check the foundation SQL in a newly created, disposable PostgreSQL cluster."""
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile

root = Path(__file__).resolve().parents[2]
sql = (root / "migrations/00001_foundation.sql").read_text(encoding="utf8")
up, down = sql.split("-- +goose Down")
checks = Path(__file__).with_name("foundation.sql").read_text(encoding="utf8")
bin_dir = os.getenv("PG_BIN", "")
env = {k: v for k, v in os.environ.items() if not k.startswith("PG")}
env["PGPASSWORD"] = secrets.token_hex(24)


def run(tool, *args, script=None):
    exe = shutil.which(tool, path=bin_dir or None)
    if not exe:
        raise SystemExit(f"Cannot find {tool}. Set PG_BIN to the PostgreSQL bin directory.")
    subprocess.run([exe, *args], env=env, input=script, text=True, check=True)


with tempfile.TemporaryDirectory(prefix="adminport-check-") as tmp:
    data = str(Path(tmp) / "database")
    pwd = Path(tmp) / "initial-password"
    pwd.write_text(env["PGPASSWORD"] + "\n", encoding="ascii")
    run("initdb", "-D", data, "-U", "ap_test", "--auth=scram-sha-256",
        "--pwfile", str(pwd), "--encoding=UTF8", "--locale=C")
    pwd.unlink()
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = str(s.getsockname()[1])
    with (Path(data) / "postgresql.conf").open("a", encoding="utf8") as config:
        config.write(f"\nlisten_addresses = '127.0.0.1'\nport = {port}\n")
        config.write("shared_buffers = '16MB'\nunix_socket_directories = ''\n")
    log = Path(tmp) / "postgres.log"
    try:
        run("pg_ctl", "-D", data, "-l", str(log), "-w", "start")
    except subprocess.CalledProcessError:
        if log.exists():
            print(log.read_text(errors="replace"))
        raise
    try:
        for label, statement in [("up", up), ("constraints", checks),
                                 ("down", down), ("up again", up)]:
            print(label, flush=True)
            run("psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-1",
                "-h", "127.0.0.1", "-p", port, "-U", "ap_test",
                "-d", "postgres", "-f", "-", script=statement)
    finally:
        run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop")
print("Foundation SQL checks passed.")

"""Check the foundation SQL or Go binary in a new disposable cluster."""
import argparse
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile
import time

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--runner", action="store_true", help="exercise adminport migrate")
args = parser.parse_args()
root = Path(__file__).resolve().parents[2]
if args.runner and not shutil.which("go"):
    raise SystemExit("The runner suite requires Go 1.26+ on PATH.")
if args.runner and not (root / "go.sum").is_file():
    raise SystemExit("Missing go.sum. Run go mod tidy and review the module metadata first.")
sql = (root / "migrations/00001_foundation.sql").read_text(encoding="utf8")
up, down = sql.split("-- +goose Down")
checks = Path(__file__).with_name("foundation.sql").read_text(encoding="utf8")
bin_dir = os.getenv("PG_BIN", "")
env = {k: v for k, v in os.environ.items()
       if not k.upper().startswith(("PG", "ADMINPORT_"))}
env["PGPASSWORD"] = secrets.token_hex(24)


def executable(tool):
    exe = shutil.which(tool, path=bin_dir or None)
    if not exe:
        raise SystemExit(f"Cannot find {tool}. Set PG_BIN to the PostgreSQL bin directory.")
    return exe


def run(tool, *args, script=None):
    subprocess.run([executable(tool), *args], env=env, input=script, text=True, check=True)


def start_cluster(data, log):
    if os.name != "nt":
        run("pg_ctl", "-D", data, "-l", str(log), "-w", "start")
        return
    # pg_ctl cannot create another restricted Windows token in some sandboxes.
    # Start the child as the same unprivileged user and wait for this data
    # directory's readiness marker, independent of other local servers.
    with log.open("w") as logs:
        process = subprocess.Popen([executable("postgres"), "-D", data], env=env,
                                   stdout=logs, stderr=logs)
    pid_file = Path(data) / "postmaster.pid"
    try:
        for _ in range(240):
            if process.poll() is not None:
                raise RuntimeError("temporary postgres exited during startup")
            if pid_file.exists() and b"ready" in pid_file.read_bytes().split():
                return process
            time.sleep(0.25)
        raise TimeoutError("temporary postgres startup timed out")
    except BaseException:
        if process.poll() is None:
            run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop")
        raise


def test_command(work, port):
    # Build in a temporary copy so a synthetic failure can never enter a release.
    src = work / "source"
    src.mkdir()
    for name in ("cmd", "migrations", "internal", "web"):
        shutil.copytree(root / name, src / name)
    for name in ("go.mod", "go.sum"):
        shutil.copyfile(root / name, src / name)
    versions = sorted(int(p.name.split("_", 1)[0])
                      for p in (src / "migrations").glob("[0-9]*.sql"))
    empty = work / "empty"
    empty.mkdir()
    build_env = {**env, "GOWORK": "off"}
    del build_env["PGPASSWORD"]

    def build(name):
        binary = work / (name + (".exe" if os.name == "nt" else ""))
        subprocess.run(["go", "build", "-mod=readonly", "-o", binary, "./cmd/adminport"],
                       cwd=src, env=build_env, check=True)
        return binary

    app = build("adminport")
    bad = src / "migrations" / f"{versions[-1] + 1:05}_failure.sql"
    # nextval survives a rollback. It proves the broken migration actually ran.
    bad.write_text("-- +goose Up\nCREATE TABLE rollback_probe (id int);\n"
                   "SELECT nextval('failure_attempt');\n"
                   "SELECT 1 / 0;\n-- +goose Down\nDROP TABLE rollback_probe;\n",
                   encoding="ascii")
    broken = build("failing")
    shutil.rmtree(src)
    pwd = env["PGPASSWORD"]
    dsn = f"postgres://ap_test:{pwd}@127.0.0.1:{port}/postgres?sslmode=disable"

    def invoke(binary, url, status, expected):
        settings = build_env.copy()
        if url:
            settings["ADMINPORT_DATABASE_URL"] = url
        result = subprocess.run([binary, "migrate"], cwd=empty, env=settings,
                                text=True, capture_output=True, timeout=150)
        output = result.stdout + result.stderr
        if pwd in output or "postgres://" in output or "ap_test" in output:
            raise RuntimeError("sensitive database configuration appeared in output")
        if result.returncode != status or output.strip() != expected:
            raise RuntimeError(f"unexpected {binary.name} result, expected {expected!r}")

    def history(attempted=False):
        statement = """
            SELECT string_agg(version_id::text, ',' ORDER BY id)
              FROM goose_db_version;
            SELECT to_regclass('public.rollback_probe') IS NULL;
            SELECT is_called FROM failure_attempt;
        """
        result = subprocess.run([executable("psql"),
                                 "-X", "-w", "-At", "-v", "ON_ERROR_STOP=1",
                                 "-h", "127.0.0.1", "-p", port, "-U", "ap_test",
                                 "-d", "postgres", "-c", statement],
                                text=True, capture_output=True, env=env, check=True)
        expected = [",".join(map(str, [0, *versions])), "t", "t" if attempted else "f"]
        if result.stdout.splitlines() != expected:
            raise RuntimeError("unexpected migration history or partial schema change")

    invoke(app, None, 1, "ADMINPORT_DATABASE_URL is required")
    invoke(app, dsn.replace(pwd, pwd + "bad"), 1,
           "database connection failed: check connectivity and credentials")
    invoke(app, dsn, 0, f"migrations applied: {len(versions)}")
    run("psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-1",
        "-h", "127.0.0.1", "-p", port, "-U", "ap_test",
        "-d", "postgres", "-f", "-", script=checks + "\nCREATE SEQUENCE failure_attempt;")
    history()
    invoke(app, dsn, 0, "migrations applied: 0")
    history()
    invoke(broken, dsn, 1, "migration failed: check schema ownership and migration history")
    history(attempted=True)
    invoke(app, dsn, 0, "migrations applied: 0")
    history(attempted=True)
    if os.name == "posix":
        from initialization import check_init
        run("createdb", "-w", "-h", "127.0.0.1", "-p", port, "-U", "ap_test", "adminport")
        init_url = dsn.replace("/postgres?", "/adminport?")
        invoke(app, init_url, 0, f"migrations applied: {len(versions)}")
        check_init(app, empty, build_env, init_url, executable("psql"), port, pwd)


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
        process = start_cluster(data, log)
    except (subprocess.CalledProcessError, RuntimeError, TimeoutError):
        if log.exists():
            print(log.read_text(errors="replace"))
        raise
    try:
        if args.runner:
            test_command(Path(tmp), port)
        else:
            for label, statement in [("up", up), ("constraints", checks),
                                     ("down", down), ("up again", up)]:
                print(label, flush=True)
                run("psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-1",
                    "-h", "127.0.0.1", "-p", port, "-U", "ap_test",
                    "-d", "postgres", "-f", "-", script=statement)
            for migration in sorted((root / "migrations").glob("[0-9]*.sql"))[1:]:
                add, remove = migration.read_text(encoding="utf8").split("-- +goose Down")
                for statement in (add, remove, add):
                    run("psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-1",
                        "-h", "127.0.0.1", "-p", port, "-U", "ap_test",
                        "-d", "postgres", "-f", "-", script=statement)
    finally:
        run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop")
        if process is not None:
            process.wait(timeout=10)
print("Migration runner checks passed." if args.runner else "Foundation SQL checks passed.")

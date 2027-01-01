"""Binary-only updates for the v0.1.0 Linux installation. Run under systemd."""
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
from urllib.request import Request, urlopen
from zipfile import ZipFile

REPO = "teamyuuga/AdminPort"
API = f"https://api.github.com/repos/{REPO}/"
PLATFORM = "2188ff7af6ef4466bc0f202e29951a8281827e023a5b0c02cdf8e548fdb61f3a"
BIN = Path("/usr/local/bin/adminport")
BACKUP = BIN.with_name("adminport.previous")
STATE = Path("/var/lib/adminport-update/revision")


def fetch(url, limit=1024 * 1024):
    with urlopen(Request(url, headers={"User-Agent": "AdminPort-update"}), timeout=20) as response:
        data = response.read(limit + 1)
        if len(data) > limit:
            raise ValueError("response exceeds limit")
        return data


def candidate():
    runs = json.loads(fetch(API + "actions/workflows/database.yml/runs?branch=main&event=push&per_page=1"))
    run = runs["workflow_runs"][0]
    if (run["head_branch"] != "main" or run["event"] != "push" or
            run["conclusion"] != "success" or run["head_repository"]["full_name"] != REPO):
        return None
    sha = run["head_sha"]
    if STATE.exists() and STATE.read_text().strip() == sha:
        return None
    artifacts = json.loads(fetch(API + f"actions/runs/{int(run['id'])}/artifacts"))["artifacts"]
    item, = [a for a in artifacts if a["name"] == "adminport-linux-amd64" and not a["expired"]]
    archive = fetch(f"https://raw.githubusercontent.com/{REPO}/deploy-linux-amd64/bundle.zip", 24 << 20)
    if "sha256:" + hashlib.sha256(archive).hexdigest() != item["digest"]:
        raise ValueError("archive does not match the successful workflow")
    with ZipFile(io.BytesIO(archive)) as package:
        if package.read("platform.sha256").decode().strip() != PLATFORM:
            raise ValueError("database or service changes require a reviewed upgrade")
        entry = package.getinfo("adminport-linux-amd64")
        if not 0 < entry.file_size <= 48 << 20:
            raise ValueError("unexpected executable size")
        binary = package.read(entry)
        expected = hashlib.sha256(binary).hexdigest() + "  adminport-linux-amd64"
        if expected not in package.read("SHA256SUMS").decode().splitlines():
            raise ValueError("binary checksum mismatch")
    if json.loads(fetch(API + "git/ref/heads/main"))["object"]["sha"] != sha:
        raise ValueError("main changed while downloading")
    return sha, binary


def restart():
    subprocess.run(["systemctl", "restart", "adminport.service"], check=True, timeout=35)
    for _ in range(20):
        try:
            with urlopen("http://127.0.0.1:8040/health", timeout=1) as response:
                if json.load(response) == {"status": "ok"}:
                    return
        except (OSError, ValueError):
            pass
        time.sleep(0.5)
    raise RuntimeError("service failed health check")


def install(binary):
    if BIN.read_bytes() == binary:
        return
    with tempfile.NamedTemporaryFile(dir=BIN.parent, delete=False) as out:
        stage = Path(out.name)
        out.write(binary)
        out.flush()
        os.fsync(out.fileno())
    try:
        stage.chmod(0o755)
        BACKUP.unlink(missing_ok=True)
        os.link(BIN, BACKUP)
        os.replace(stage, BIN)
        try:
            restart()
        except Exception:
            os.replace(BACKUP, BIN)
            restart()
            raise
    finally:
        stage.unlink(missing_ok=True)


if __name__ == "__main__":
    result = candidate()
    if result:
        revision, payload = result
        install(payload)
        STATE.write_text(revision + "\n")
        print("Verified AdminPort", revision)

"""Only for a disposable GitHub-hosted Ubuntu VM with a fresh local cluster."""
import os
import pty
import secrets
import select
import subprocess
import time

if os.getenv("GITHUB_ACTIONS") != "true" or os.getenv("RUNNER_ENVIRONMENT") != "github-hosted":
    raise SystemExit("requires an ephemeral GitHub-hosted runner")

master, slave = pty.openpty()
password = secrets.token_hex(20).encode()
proc = subprocess.Popen(["bash", "install.sh", "https://admin.example.invalid"],
                        stdin=slave, stdout=slave, stderr=slave)
output = bytearray()
deadline = time.monotonic() + 60
try:
    for prompt, answer in [(b"Administrator email: ", b"test@example.invalid"),
                           (b"Password: ", password), (b"Confirm password: ", password)]:
        while prompt not in output:
            if time.monotonic() > deadline or proc.poll() is not None:
                raise RuntimeError("installer stopped before expected prompt")
            if select.select([master], [], [], 0.2)[0]:
                output.extend(os.read(master, 4096))
        os.write(master, answer + b"\n")
    while proc.poll() is None:
        if time.monotonic() > deadline:
            raise TimeoutError("installer timeout")
        if select.select([master], [], [], 0.2)[0]:
            output.extend(os.read(master, 4096))
    if proc.returncode != 0:
        raise RuntimeError("installer failed")
except Exception:
    print(output.replace(password, b"[redacted]").decode(errors="replace"))
    raise
finally:
    if proc.poll() is None:
        proc.kill()
        proc.wait()
    os.close(master)
    os.close(slave)
print("Native installer and systemd startup passed.")

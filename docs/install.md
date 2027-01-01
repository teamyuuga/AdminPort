# Native installation for v0.1.0

This milestone covers a public landing page, a single administrator, device
management, optional MFA and per-site settings. Collection, visitor counts,
and scheduled retention are pending. See [optional binary updates and
HTTPS routing](updates.md) for existing v0.1.0 installations.

## Before installation

Use a fresh Ubuntu 24.04 amd64 host or a host with the following names free.
The first-install script expects systemd, sudo, Python 3, curl, iproute2,
PostgreSQL 16+ with the local peer authentication defaults, and the standard
socket at /var/run/postgresql on port 5432. It needs a free loopback port 8040.
No Docker, Node or Go toolchain is needed on this host.

The script creates Linux accounts and PostgreSQL roles named `adminport_owner`
and `adminport`, a dedicated database named `adminport`, a systemd unit,
`/usr/local/bin/adminport` and `/etc/adminport/`. The schema owner runs
migrations and setup. The service runs with [restricted grants](../deploy/runtime.sql)
and a separate identity. No database password is needed with peer authentication.
Use a non-root SSH account with sudo and an interactive terminal.

1. Obtain the **adminport-linux-amd64** artifact from a trusted, successful
   main build of the intended revision. Actions retains builds for seven days.
   Extract it into a new private directory. Inspect the installer and unit.
   The checksum detects corruption. Verify the build source independently.
2. Run these commands in the extracted directory, substituting your real
   HTTPS origin. Use a new administrator password of 15–128 characters.
   The sudo prompt is for the SSH account's password.

   ```sh
   sha256sum -c SHA256SUMS
   bash install.sh https://admin.example.org
   ```

3. Verify the local service before configuring the public hostname.

   ```sh
   curl -fsS http://127.0.0.1:8040/health
   sudo systemctl restart adminport
   sudo systemctl show adminport -p ActiveState -p MemoryCurrent -p MemoryPeak
   curl -fsS --retry 5 --retry-connrefused http://127.0.0.1:8040/health
   ```

4. Store a protected backup of `/etc/adminport/mfa.key` separately from
   database backups. Keep PostgreSQL and 8040 private. The installer leaves
   Nginx, DNS, TLS and external routing unchanged. Use a trusted HTTPS proxy
   that preserves the exact Host and Origin, applies login throttling and
   prevents public access over plaintext HTTP. Verify the hostname and TLS
   certificate before entering any credentials. Restrict initial access to
   the operator until [MFA and recovery](recovery.md) are configured.
5. Add a site and verify tracking starts disabled. Sign out, restart the
   service, verify the old session is rejected and sign in again to check
   the saved site. Review the audit actions with the owner account.

   ```sh
   sudo -u adminport_owner psql -X -d adminport -c 'SELECT action,succeeded,count(*) FROM audit_logs GROUP BY 1,2 ORDER BY 1,2'
   ```

## Interrupted installation and upgrades

Installation spans system accounts, a database and files. It is not atomic.
The script stops on errors and refuses to replace existing resources. Inspect
the failed step and the service journal locally. Never delete an existing
database or regenerate a key to retry. If only the interactive setup failed,
check the administrator count as the owner. With zero rows and migrations
complete, resume from the following commands.

```sh
cd /
sudo -u adminport_owner env ADMINPORT_DATABASE_URL='postgres:///adminport?host=/var/run/postgresql&sslmode=disable' /usr/local/bin/adminport init
sudo systemctl daemon-reload
sudo systemctl enable --now adminport
```

For an existing administrator use [operator recovery](recovery.md).
Before upgrades preserve the executable, unit, configuration, key and a
verified database backup. Review migrations and compatibility first. This
installer is for new installations only. Never run down migrations against
a live database. To stop the service without removing data use
`sudo systemctl disable --now adminport`.

## Reproduce the measurements

Use the [disposable test guide](../tests/database/README.md) on Linux.
The GitHub job builds the React assets, runs the compiled runner suite with
Chrome and reports the service process's Linux VmRSS just after the first
health response and VmHWM before each shutdown. The first process handles
two concurrent password checks, session operations and browser site edits.
The second loads persisted data and exercises MFA and recovery.

| Linux run | Startup RSS | First process peak | Second process peak |
| --- | ---: | ---: | ---: |
| [Default Go settings](https://github.com/teamyuuga/AdminPort/actions/runs/53097674549) | 12,792 KiB | 146,088 KiB | 141,548 KiB |
| [96 MiB Go target, two logical processors](https://github.com/teamyuuga/AdminPort/actions/runs/53097934393) | 12,672 KiB | 110,160 KiB | 112,560 KiB |

These are individual Ubuntu runner samples. They exclude PostgreSQL, Chrome,
Nginx and other services. The Go memory target is soft. The sample unit sets
MemoryHigh to 192 MiB and MemoryMax to 256 MiB. A hard limit can terminate
the process. Verify actual host usage before accepting traffic. Ingestion
and reporting load remain unmeasured.

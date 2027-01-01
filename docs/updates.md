# Native binary updates

The upstream repository publishes the tested Linux amd64 Actions archive to
the public `deploy-linux-amd64` branch after both main checks succeed. Forks
do not publish automatically. The separate publication job uses the workflow
token and has no VPS access. No SSH keys or service credentials are needed
by GitHub. The archive includes no production configuration.

## Enable on an existing v0.1.0 installation

Use the scripts from the reviewed source revision on an Ubuntu host with
systemd, Python 3.10+, sudo and outbound HTTPS to GitHub. Verify your database
and service match v0.1.0 before enabling. The script assumes the original
installation paths and user. Review changes to main with the same care as
a production deployment. Updates replace the executable run as adminport.

1. For a host behind a trusted HTTPS edge, review `deploy/nginx.conf.in`.
   The edge must replace X-Forwarded-Proto and preserve Host. Restrict port 80
   to the trusted edge. The login throttle is shared by the virtual host.
   Run `bash deploy/route.sh admin.example.org` for a new site only. The
   script removes the new route if the public access checks fail. Confirm
   HTTPS, sign in and [enroll MFA](recovery.md). Never share setup codes.
2. Run `bash deploy/enable-updates.sh` after the first successful publication.
   This installs a root-owned updater and timer. It checks approximately
   every ten minutes. It uses the latest successful main push only if it is
   still the current head. Failed or in-progress builds leave the service alone.
3. Inspect `sudo journalctl -u adminport-update.service -n 30 --no-pager`
   and `sudo cat /var/lib/adminport-update/revision`. The update client
   compares the archive to the digest returned by the GitHub Actions API,
   checks the binary checksum and reads only the binary and metadata.
   Expired artifacts or API failures require a fresh successful push or
   restored connectivity. An unchanged binary avoids a restart.

Changes to migrations, runtime grants or the service unit block automated
installation. Back up the database and key, review and apply the platform
upgrade separately, then review the new fingerprint before changing the
updater. It never applies migrations or runs scripts from the archive.
The update service holds the binary in memory during verification. Monitor
both service units on a small host.

## Pause and recover

For a platform migration, use the package from a successful main build.
In a private staging directory extract the archive and copy
`deploy/upgrade.sh`, `deploy/nginx.conf.in` and `deploy/update.py` from the
same reviewed revision. Run `bash upgrade.sh admin.example.org 8` for
migration 00008 with the documented Nginx setup. It pauses binary updates,
checks the backup archive, runs owner migrations, reapplies the runtime
grants and tests the public service before resuming the timer with the new
platform fingerprint. Database changes in this path are additive. On failure
the script restores the previous executable and configuration. The previous
database backup remains available and the timer stays stopped.

Run `sudo systemctl disable --now adminport-update.timer` and let any active
update finish. A failed health check after a swap restores the previous
executable and restarts it. A later timer tick can retry the same revision.
For manual rollback of a successful binary change, verify the previous
binary and database compatibility first, then run:

```sh
sudo install -m 0755 /usr/local/bin/adminport.previous /usr/local/bin/adminport.rollback
sudo mv -T /usr/local/bin/adminport.rollback /usr/local/bin/adminport
sudo systemctl restart adminport
curl -fsS --retry 5 --retry-connrefused http://127.0.0.1:8040/health
```

Leave the timer disabled until a corrected main revision passes. Resume with
`sudo systemctl enable --now adminport-update.timer`.

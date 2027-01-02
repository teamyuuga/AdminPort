# Portfolio reset and v2 cutover

This is a reset of the dedicated AdminPort installation. The new database
starts with one new administrator and the portfolio site. It does not copy
old users, credentials, sessions, campaigns, or analytics. Portfolio site
files and other databases and services are outside the reset.

## Prepare without downtime

1. Verify the Linux bundle came from the exact successful GitHub Actions run.
   Stage it in a private VPS directory with the reviewed
   `deploy/prepare-v2-reset.sh`. Verify its digest and checksums.
2. In an interactive VPS terminal, run
   `bash prepare-v2-reset.sh https://example.org https://www.example.org`.
   This creates an isolated database and asks for the new administrator
   credentials. Record the public site ID it prints. The running installation
   keeps its database and configuration.
3. On a device that can reach the candidate through the trusted HTTPS edge,
   verify password sign-in, a report, campaign creation and collection from an
   exact allowlisted origin. Keep the candidate off public routing until its
   credentials and access rules are checked.
4. In the portfolio checkout, build with the new site ID and mode
   `aggregate`. Inspect the rendered `data-aggregate-event` values and set
   `ADMINPORT_AGGREGATE_ACTIONS` to that comma-separated list in the v2 service
   configuration. Populate `ADMINPORT_AGGREGATE_SITE` with the new site ID.

## Cut over

The `deploy/activate-v2-reset.sh` operator script performs the switch and
restores the previous installation if its health checks fail. Stage it with
the candidate bundle, the reviewed Nginx template and the existing updater.
Pass the AdminPort hostname, portfolio HTTPS origin, staged site UUID, and
the comma-separated click labels as explicit arguments.

Pause the update timer. Preserve the current executable, service environment
and Nginx site for rollback. Stop only the AdminPort service. Check that no
other processes are connected to either AdminPort database before renaming
the live `adminport` database to a temporary retired name and the fresh
`adminport_v2_stage` database to `adminport`. Install the verified v2 binary
and configuration and reload the AdminPort Nginx route with the v2 collection
rate limit. Restart AdminPort and verify health, login, scope, and a campaign
request. Replace the portfolio site ID and publish through its existing
GitHub Actions workflow. Retest the live page and verify the dashboard.

Only resume automatic updates after installing the updater with the new
platform fingerprint. If anything fails before the cutover is verified,
stop the service and restore the previous database name, binary and
configuration. Do not run down migrations on a live database.

## Retire the old installation

After the new install and portfolio collection are verified, remove the
retired database and its old MFA key from the VPS. Review any historical
backups separately before deleting them. The stable v2 release notes should
state that reports count page loads, that geography and returning visitors
are outside scope, and that no other sites were enabled.

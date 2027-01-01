# Native release checklist

Use the protected main branch and a successful GitHub Actions build.
Record the revision and check run for each item before publishing a tag.

1. Run the disposable PostgreSQL checks on the minimum supported version.
   Verify fresh installation, the v0.1.0 upgrade, restoration into a fresh
   instance, restart, and recovery. Keep the original database while testing a
   restored copy. The Linux runner exercises the release binary without Docker.
2. Verify Chromium and Firefox sign-in, session revocation and site settings.
   Verify cross-origin collection with a permitted site and confirm a sibling
   origin cannot read admin data. Check consent, withdrawal, duplicate replay,
   privacy filter behavior and separate expiry.
3. Confirm report totals and CSV scope against synthetic visits. Confirm the
   public aggregate is explicitly enabled for one site and suppressed when
   its window is incomplete or the count is below five.
4. Measure idle and peak memory with authentication, ingestion and reports
   during realistic concurrent use. Record the VPS's co-hosted service budget.
5. Verify the [installation](install.md), [upgrades](updates.md), [tracker](tracker.md)
   and [diagnostics](diagnostics.md) guides. Confirm version history, release
   notes and the [v1 API and tracker compatibility policy](decisions/002-versioning.md).
6. Use a disposable site to verify browser collection after the production
   deploy checks. Enable the portfolio's consent controls after registering the
   site and verifying its exact allowed origins. Invite the owner and tester
   browsers to register themselves before collecting those visits.

Stable release gates remain open when evidence for an item is missing.
Publish known limits, including the exact measurement environment and
features that require a separate edge or operator setting.

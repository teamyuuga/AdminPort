# Working on AdminPort

## Resume a session

1. Read README.md, docs/architecture.md, docs/analytics.md, docs/database.md
   and the relevant accepted decisions in docs/decisions/.
2. Check the working tree, recent commits and the active GitHub issue or PR.
   Preserve unfinished work. Compare the README with the actual files.
3. Identify the last verified result, blockers and the next small deliverable.
   Distinguish planned features from running code.

## Constraints

- Keep the native Go service small enough to share a 1 GB VPS. Use bounded
  queues, database pools and background work. Keep Docker optional.
- Keep administrator credentials, analytics identifiers and site IDs separate.
  Scope all site data access by site ID. Check access on the server.
- Do not commit secrets, production logs, analytics exports or real visitor data.
  Use synthetic examples. Keep raw IPs and sensitive URLs out of analytics.
- Preserve the v1 contract and follow the decisions in docs/decisions/.
- Add new Goose migrations for changes to released schemas. Exercise up, down
  and up again on disposable PostgreSQL only. Never test rollback or seed data
  against a user's running database. See tests/database/README.md.

## Leave a useful handoff

- Run checks appropriate to the change. Report what passed and what could not
  be verified. Keep docs and examples in the same change as the relevant code.
- Update the README milestone and next action when they change. For a new
  architectural decision record the motivation, alternatives, consequences and
  status. Mark superseded records and link their replacements.
- Reference the active issue when available. When authorized to update GitHub,
  record the verified result, remaining blocker and next action there. Otherwise
  provide that handoff in the final response. Do not infer permission to publish,
  close issues, merge or deploy from these instructions alone.

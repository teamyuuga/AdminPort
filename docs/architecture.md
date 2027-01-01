# Architecture decisions

AdminPort will run as a modular monolith. A single Go executable will serve
the public landing page, private dashboard, analytics API and tracking script.
PostgreSQL is the only required external service.

## Backend

- Use Go with Chi for HTTP routing and explicit validation of request structs.
- Use PostgreSQL with pgx, SQL queries compiled by sqlc and Goose migrations.
- Use server-side sessions for the single administrator. No public signup.
- Use environment variables for configuration, slog for structured logging
  and the standard Go testing package for tests.
- Use native Go scheduling with bounded workers, queues and database pools.
  Aggregate historical reports in SQL and paginate dashboard queries.

## Client

The first React screen manages sites. Go handles navigation between this screen
and the existing sign-in and device pages. The site manager uses TypeScript,
Vite, Tailwind, TanStack Query and Table, Zod, Lucide and a local button
component. A native dialog keeps the strict style policy intact. Charts and
client routing are deferred until there are reports to navigate.

### Target stack

Build the dashboard with React, TypeScript, Vite, Tailwind CSS and shadcn/ui.
Use React Router, TanStack Query, TanStack Table, Zod, Apache ECharts and Lucide.
Bundle the framework-independent TypeScript tracker separately with esbuild.
Support automatic collection, HTML attributes and a JavaScript API.

## Deployment

Embed the compiled frontend, tracker and migrations in the executable.
Run it as an unprivileged systemd service behind Nginx on Linux.
Docker support is optional. The native installation must work without it.
Keep deployment builds off the production VPS.

The target environment is a shared 1 GB VPS. Measure idle and peak memory
under load, including login bursts, ingestion and report generation.
Avoid additional infrastructure until measurements justify it.

## Planned layout

| Directory | Responsibility |
| --- | --- |
| `cmd/adminport/` | Executable entry point and administrative commands |
| `internal/` | Analytics, authentication, configuration, database, server and event ingestion |
| `dashboard/` | React application source and three-file build check |
| `web/` | Public pages, account pages and embedded dashboard output |
| `tracker/` | Browser library distributed to tracked sites |
| `migrations/` | PostgreSQL schema changes |
| `docs/` | Design decisions and usage documentation |
| `.github/` | Repository templates and workflows |

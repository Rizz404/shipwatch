# Decisions

Why Shipwatch is designed this way, one record per decision (ADR: architecture decision record).

Numbers are permanent. When a decision changes, add a new record and mark the old one **Superseded by ADR-NNN**. **Proposed** means the owner has not confirmed it yet.

Template:

```markdown
## ADR-NNN: Short statement of the decision

**Status:** Accepted, YYYY-MM

**Context:** the problem and the options that mattered.

**Decision:** what we chose.

**Consequences:** what it gives us and what it costs.
```

## ADR-001: A separate small application

**Status:** Accepted, 2026-12

**Context:** The options were Telegram messages only, a Grafana dashboard, or a small web application. Messages alone give no overview. Grafana is already installed, but it still needs a collector and is a poor fit for lists of releases and pull requests.

**Decision:** Build a small web application that also sends Telegram messages.

**Consequences:** The page fits the question and can be shown in a portfolio. It is one more application to maintain, so anything GitHub, Grafana, or uptime-monitor already does stays out.

## ADR-002: Go, htmx, and SQLite in one container

**Status:** Accepted, 2026-12

**Context:** The page shows data that changes every few minutes and has almost no input. `access-gate` already uses this stack with a login and one-time codes.

**Decision:** One Go binary with server-rendered pages, htmx, and the pure-Go `modernc.org/sqlite` driver.

**Consequences:** Low memory use, no separate frontend build, and login code that can be reused. Highly interactive screens would be harder to add.

## ADR-003: Read-only

**Status:** Accepted, 2026-12

**Context:** Buttons for rerun, deploy, and rollback would save a click, but the application would then hold permission to change production.

**Decision:** The first version has no actions. Problems link to GitHub.

**Consequences:** A stolen session or token cannot change anything. Acting on a problem takes one more step.

## ADR-004: The server reports its own state

**Status:** Accepted, 2026-12

**Context:** Shipwatch needs the commit that production really runs. There were three sources:

- **GitHub deployments.** On 24 December 2026, run 51484515014 of `lrc-translate` only read the staging status, and GitHub still recorded a staging deployment. A rollback runs from `main` too, so its entry would carry the `main` commit instead of the restored one.
- **Deployment records in `platform-infra`.** They are correct, but arrive minutes later through a pull request and say nothing about running staging.
- **The server's `active.json`.** The deployment runtime writes it after verifying the release.

**Decision:** A small exporter on the server writes a status file from `active.json` and Docker. Shipwatch reads it through a read-only mount.

**Consequences:** The state is correct after rollbacks and includes staging. It needs a change in `platform-infra`, and Shipwatch must run on the same server. Giving the container the Docker socket was rejected, because that equals root access.

## ADR-005: Webhooks only trigger a refresh

**Status:** Accepted, 2026-12

**Context:** Applications should update almost immediately, the other repositories may lag. Deliveries can be lost, repeated, or arrive out of order.

**Decision:** Poll all repositories every 2 minutes. The five applications also send webhooks, which only mean "refresh this repository now".

**Consequences:** There is one path for data, and a missed webhook only costs time. Each webhook costs some API requests, so refreshes are combined.

## ADR-006: The database can be rebuilt

**Status:** Accepted, 2026-12

**Context:** The deployment runtime refuses a promotion when the staging and production SQLite schemas differ, and production must keep its schema during a release. Every schema change would need manual work by the operator.

**Decision:** Treat the database as a cache. Register the application with the runtime's `stateless` adapter, and put the schema version in the file name, such as `shipwatch-v1.db`. A new schema starts with a new file and loads it from GitHub.

**Consequences:** Releases and rollbacks never wait for a migration, because each version opens its own file. The runtime makes no database backup. Nothing that exists only in this database may be important. After a schema change, the first load takes longer and sends no notifications for old events.

## ADR-007: Public page without private traces

**Status:** Accepted, 2026-12

**Context:** The page is also a portfolio piece, but three monitored repositories are private and alerts describe open weaknesses.

**Decision:** Visitors see public repositories in full, plus one total per alert severity and one number for running staging. Totals count public repositories only. A request for a private repository answers `404`, the same as an unknown name.

**Consequences:** One page serves both audiences. Each query must know who is asking, and that needs its own tests. The totals still tell visitors that open alerts exist, which the owner accepted.

## ADR-008: Alpine runtime image

**Status:** Accepted, 2026-12

**Context:** `access-gate` uses a distroless image. The shared container workflow runs `id -u` inside the container, and the deployment runtime requires a Docker health check.

**Decision:** Use Alpine with a non-root user.

**Consequences:** The shared pipeline works unchanged. The image has more packages that can receive CVEs, so `apk upgrade` runs after the application files are copied.

## ADR-009: Fine-grained personal access token

**Status:** Accepted, 2026-12

**Context:** A GitHub App has short-lived tokens and its own webhook, but needs a private key and more setup. There is one owner and ten fixed repositories.

**Decision:** Use a fine-grained token with read-only permissions for the ten repositories. Webhooks are created once per application by the owner.

**Consequences:** Simple to set up. The token expires and must be renewed by hand, and a new repository must be added to it. Move to a GitHub App if either becomes a burden.

## ADR-010: Hand-written CSS without a build step

**Status:** Accepted, 2026-12

**Context:** `access-gate` builds CSS with Tailwind, which needs Node.js and a committed output file. Shipwatch has seven templates.

**Decision:** Write one plain CSS file and embed it. There is no Node.js anywhere in the build.

**Consequences:** One toolchain, no generated file to keep in step, and a smaller image to scan. Styles are reused through class names that are maintained by hand.

## ADR-011: One document per repository in the cache

**Status:** Accepted, 2026-12

**Context:** The plan had a table for each kind of data. All of it except runs is read and replaced per repository, never queried across repositories.

**Decision:** Store runs, the ETag cache, the outbox, and small values in their own tables. Everything else about a repository is one JSON document in `repositories`, next to its visibility column.

**Consequences:** Far less SQL, and one place where visibility is filtered. A query across alerts or pull requests happens in Go.

## ADR-012: Fixed small subnets for the Compose projects

**Status:** Accepted, 2026-12

**Context:** The server's default Docker address pools are used up, so Compose could not create a network. Widening the pools needs a daemon restart, which would stop every container on the host.

**Decision:** Staging uses `10.231.90.0/28` and production `10.231.90.16/28`. The production gateway `10.231.90.17` is the only trusted proxy.

**Consequences:** No other container is touched, and the address that may set the client IP stays the same across releases. A new project on this host has to choose its own range.

## ADR-013: Highway wayfinding in charcoal

**Status:** Accepted, 2026-12

**Context:** The owner compared three directions: road signs, a departure board, and the common white dashboard. The road signs were built first in guide-sign green, and the owner then compared four theme colours.

**Decision:** Use the road-sign direction with a charcoal theme. Green means healthy and nothing else. The details are in [DESIGN.md](../DESIGN.md).

**Consequences:** State colours stand out against a neutral frame. The Overpass fonts are embedded in the binary, about 120 KB.

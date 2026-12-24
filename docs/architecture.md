# Architecture

How the parts fit together. Reasons are in [decisions](decisions.md).

## Overview

```mermaid
flowchart LR
    GH[GitHub API] -- "polling" --> S[Sync]
    WH[GitHub webhooks] -- "refresh this repository" --> S
    EX[Status exporter on the server] -- "status.json, read-only" --> S
    S --> DB[(SQLite)]
    DB --> R[Release rules]
    R --> W[Web pages]
    R --> N[Telegram]
    W --> V[Visitor]
    W --> O[Owner]
```

Everything except the exporter runs in one Go process. The exporter is a small script on the server and belongs to `platform-infra`.

## Data sources

| Data | Source | When |
| --- | --- | --- |
| Newest `main` commit, runs, pull requests | GitHub REST API | Every 2 minutes, and after a webhook |
| Jobs and steps | GitHub REST API | For running runs, and once for failed ones |
| Pull request merge state | GitHub REST API, one request per open pull request | When the pull request, its runs, or `main` changes |
| Dependabot alerts | GitHub REST API | Every 15 minutes |
| Workflow versions | Workflow files and tags on GitHub | When `main` changes, tags hourly |
| Production and staging on the server | `status.json`, written every minute | Every 10 seconds |
| Production on Vercel | GitHub deployments created by `vercel[bot]` with status `success` | Every 2 minutes, and after a webhook |

GitHub's deployment list is **not** used for applications on the server. A workflow that only reads staging status also creates a deployment there, so the newest entry does not prove what is running. See [ADR-004](decisions.md#adr-004-the-server-reports-its-own-state).

### GitHub requests

- Requests run one at a time and send the stored `ETag`. An unchanged answer (`304`) does not count against the rate limit.
- Three requests for eleven repositories every 2 minutes is at most 990 per hour, before savings from `304`; each open pull request adds two. The limit measured for the owner's account is 5,000 per hour.
- On a rate limit, wait as long as `retry-after` or `x-ratelimit-reset` says. Without either, wait one minute and double it on each failure.
- A `404` can mean missing permission. Show it as a source error, not as "nothing found".

Fine-grained tokens have no permission for the checks endpoint in GitHub's permission list. Pull request results therefore come from workflow runs with the same head commit, plus commit statuses for Vercel.

### Webhooks

`POST /webhooks/github` receives `push`, `pull_request`, `workflow_run`, and `workflow_job`.

1. Limit the body size to 5 MiB.
2. Check `X-Hub-Signature-256` against the raw body in constant time.
3. Check that the repository is configured.
4. Mark the repository for refresh and answer `202`.

The payload is never stored as data. Sync reads the current state from the API, so a lost, repeated, or reordered delivery cannot produce a wrong state. Refreshes of one repository are combined to at most one every 5 seconds, because one release sends dozens of job events.

### Server status file

The exporter runs every minute as root, like the existing idle staging timer. It writes a temporary file and renames it, so readers never see half a file. The container mounts the **directory** read-only, because a mounted file would keep pointing to the old one after a rename.

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-24T02:23:00Z",
  "targets": [
    {
      "repository": "Rizz404/lrc-translate",
      "environment": "production",
      "source_sha": "684bf5b4c5e633582f6fd3641850b90cf20064f6",
      "sequence": 25,
      "pending": false,
      "running": true,
      "started_at": "2026-12-24T02:21:45Z"
    }
  ]
}
```

It contains no secrets, paths, or error text. Values come from the deployment runtime's verified `active.json` and from Docker. `pending` is true when an unfinished transaction exists.

## Freshness

| Source | Out of date after |
| --- | --- |
| Runs, commits, pull requests | 10 minutes |
| Server status file | 5 minutes |
| Alerts | 1 hour |

Out-of-date data stays visible with its age. The release state becomes **Unknown** when the production or `main` commit is out of date, and no notification is sent from out-of-date data.

## Storage

SQLite in WAL mode on a named volume. One process writes.

| Table | Holds |
| --- | --- |
| `repositories` | Name, visibility, and one document with everything else about the repository ([ADR-011](decisions.md#adr-011-one-document-per-repository-in-the-cache)) |
| `runs` | Runs of the last 90 days, with the running or failed job and step |
| `http_cache` | `ETag` and answer per request |
| `outbox` | Notifications with a unique key and their delivery state |
| `meta` | Small values such as the `platform-workflows` tags |

Everything can be loaded again from its source. See [ADR-006](decisions.md#adr-006-the-database-can-be-rebuilt) for how schema changes work.

## Release rules

One pure function takes the stored facts and the current time, and returns one of the [release states](prd.md#release-states). Pages and notifications both use it, so they cannot disagree.

## Notifications

A new event is written to `outbox` with a key such as `held:lrc-translate:<commit>`. The key is unique, so an event is recorded once. A sender delivers waiting rows and retries with increasing delays.

A crash between sending and saving can cause one repeated message. That is preferred over losing one.

The bot reads commands with long polling, so it needs no public route. Replies are built from the same views as the pages. Only the configured chat is answered.

## Web

Pages are rendered on the server. htmx reloads the changing part every 15 seconds, and a link pauses it. Charts are SVG made on the server, without a chart library. All assets are embedded in the binary, and the style sheet address changes with its content.

| Route | Visitor | Owner |
| --- | --- | --- |
| `GET /` | Public repositories and totals | All repositories |
| `GET /repos/{name}` | Public repositories, otherwise `404` | All repositories |
| `GET /pulls` | Public repositories | All repositories |
| `GET /history` | Public repositories | All repositories |
| `GET /alerts`, `GET /staging` | Redirect to login | Details |
| `GET /login`, `POST /login`, `POST /logout` | Yes | Yes |
| `POST /webhooks/github` | GitHub, with a signature | |
| `GET /healthz` | Process is alive | |
| `GET /healthz/data` | `503` when a main source is out of date | |

`/healthz` must work without a GitHub token, because CI starts the container without secrets. `/healthz/data` is for uptime-monitor and returns only a status.

## Security

| Risk | Protection |
| --- | --- |
| Private data on public pages | The viewer is a required argument of every query, and private rows are filtered in the database layer. Unknown visibility counts as private. Tests request every public route with a private repository in the data. |
| Stolen GitHub token | Read-only, limited to the ten repositories, with an expiry date. It can still read the code of private repositories, so it is kept only in the server environment file. |
| Control of the server | No Docker socket, SSH key, or write mount. The container sees one directory, read-only. |
| Forged webhook | Signature check. A valid replay only causes a refresh. |
| Guessed password | bcrypt, one-time code, and a lock after 5 failures for 15 minutes, as in `access-gate`. |
| Cross-site requests | `SameSite=Strict`, `HttpOnly`, `Secure` cookies and a token in forms. |
| Injected text from pull request titles | Escaped by `html/template`, and a content security policy without inline scripts. |

Showing alert totals in public was the owner's choice. The total is not split per repository, so it does not point to a weak target.

## Failure behavior

| Failure | Result |
| --- | --- |
| GitHub is down | Last data with its age, no new notifications |
| Webhooks stop | Polling continues every 2 minutes |
| Exporter stops | Server applications become Unknown after 5 minutes |
| Telegram is down | Messages wait in the outbox |
| Shipwatch is down | uptime-monitor reports it. Applications and deployments are not affected. |

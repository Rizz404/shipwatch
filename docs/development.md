# Development

How the code will be organized and tested. This is a plan until [milestone 1](plan.md#m1-collect) is finished.

## Requirements

- Go, at the version set in `go.mod`
- Node.js, only to rebuild the CSS
- A read-only GitHub token to load real data

## Planned structure

```text
main.go              Start-up, configuration, and commands
internal/github/     API client: ETag, paging, rate limits
internal/sync/       When to load what, and the refresh queue
internal/store/      SQLite schema and queries
internal/release/    Release rules, no input or output
internal/notify/     Outbox and Telegram
internal/web/        Routes, login, webhook, templates, static files
testdata/            Recorded API answers with invented names
```

Split further only when a package becomes hard to read.

## Commands

| Command | Purpose |
| --- | --- |
| `go run . serve` | Start the web server and sync |
| `go run . status` | Load once and print the release states |
| `go run . hash` | Create a password hash |
| `go run . totp` | Create a one-time code secret |
| `go test ./...` | Run all tests |

Settings are listed in [operations](operations.md#configuration).

## Tests

No test contacts GitHub or Telegram. API answers come from `testdata/` through a local test server.

| Area | Must be covered |
| --- | --- |
| Release rules | Every state, the order of the rules, out-of-date data, and the `lrc-translate` #66 case |
| GitHub client | `304`, several pages, rate limits, `404`, and broken answers |
| Webhook | Valid, missing, and wrong signatures, a body that is too large, and an unknown repository. GitHub publishes a [test value](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries#testing-the-webhook-payload-validation) for the signature. |
| Privacy | Every public route, with a private repository in the data |
| Notifications | Once per event, after a restart, and on an empty database |
| Login | Lock after failures, one-time code, and expired sessions |
| Status file | Missing, old, and invalid files, and an unknown `schema_version` |

Test data must not contain names or content from private repositories.

## Workflow

- Work on a branch and open a pull request. `main` is protected and releases automatically.
- Commit messages use one line: `type(scope): description`.
- CI uses the shared Go, security, container, and delivery workflows from [platform-workflows](https://github.com/Rizz404/platform-workflows).
- After changing CSS classes, rebuild the CSS and commit the result.
- Update the documents in the same pull request as the behavior.

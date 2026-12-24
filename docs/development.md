# Development

How the code is organized and tested.

## Requirements

- Go, at the version set in `go.mod`
- Node.js, only to rebuild the CSS
- A read-only GitHub token to load real data

## Structure

```text
main.go, serve.go    Start-up, configuration, and commands
internal/github/     API client: ETag, paging, rate limits
internal/sync/       When to load what, and the refresh queue
internal/store/      SQLite schema and queries
internal/release/    Release rules, no input or output
internal/notify/     Outbox and Telegram
internal/web/        Routes, login, webhook, templates, static files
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

No test contacts GitHub or Telegram. A local test server answers with invented data that the tests contain.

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
- A change that touches only `*.md` files in the root, `docs/`, `.impeccable/`, or `.github/dependabot.yaml` runs only the secret scan and is not released. **Re-run all jobs** on the newest `main` run releases it anyway.

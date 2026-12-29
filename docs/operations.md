# Operations

How Shipwatch is set up, deployed, and repaired.

## Configuration

Secrets are stored only in the environment file on the server, never in Git.

| Variable | Secret | Purpose |
| --- | --- | --- |
| `SHIPWATCH_ADDR` | | Listen address |
| `SHIPWATCH_DATA_DIR` | | Directory for the database |
| `SHIPWATCH_STATUS_FILE` | | Path to `status.json` |
| `SHIPWATCH_TRUSTED_PROXIES` | | Addresses allowed to set the client IP |
| `SHIPWATCH_GITHUB_TOKEN` | Yes | Read-only token |
| `SHIPWATCH_WEBHOOK_SECRET` | Yes | Webhook signature |
| `SHIPWATCH_ADMIN_HASH` | Yes | bcrypt hash of the password |
| `SHIPWATCH_TOTP_SECRET` | Yes | One-time codes |
| `SHIPWATCH_TELEGRAM_TOKEN`, `SHIPWATCH_TELEGRAM_CHAT_ID` | Yes | Notifications. Empty turns them off. |
| `SHIPWATCH_NOTIFY` | | Comma-separated types: `release`, `ci`, `alert`, `success`. Empty means all, `none` means no message. |
| `SHIPWATCH_PUBLIC_URL` | | Address used in messages. Default `https://shipwatch.nexlabs.cloud` |

Without a GitHub token the application starts, answers `/healthz`, and shows that no source is configured. Without a password hash or one-time code secret, login is turned off.

The list of repositories is part of the code, because each one needs a kind and a source.

## GitHub token

Create a fine-grained token for only the [monitored repositories](prd.md#monitored-repositories), with an expiry date and these **read-only** permissions:

| Permission | Used for |
| --- | --- |
| Metadata | Required by GitHub |
| Actions | Runs and jobs |
| Commit statuses | Vercel result on pull requests |
| Contents | Commits, comparison, workflow files, tags |
| Dependabot alerts | Alerts |
| Deployments | Vercel production version |
| Pull requests | Pull requests and merge state |

Add a calendar reminder before it expires.

## Webhooks

Each of the five applications that the table marks as webhook has one, created on 24 December 2026:

| Setting | Value |
| --- | --- |
| Payload URL | `https://shipwatch.nexlabs.cloud/webhooks/github` |
| Content type | `application/json` |
| Secret | Same value as `SHIPWATCH_WEBHOOK_SECRET` |
| SSL verification | On |
| Events | Pushes, pull requests, workflow runs, workflow jobs |

The Shipwatch token cannot create webhooks, so they are made with the owner's GitHub login. Shipwatch itself is polled.

## Deployment

Shipwatch uses the same delivery path as the other server applications: CI, image, staging, production, record.

| Item | Staging | Production |
| --- | --- | --- |
| Port on `127.0.0.1` | `18004` | `8004` |
| Database adapter | `stateless` | `stateless` |
| Stops after promotion | Yes | No |
| Telegram and webhooks | Off | On |
| Domain | None | `shipwatch.nexlabs.cloud` |

The container has a volume for the database and a read-only mount of `/var/lib/platform-status`.

### Flash release

For a change you are completely sure of, label the pull request and merge it without waiting for its checks:

```sh
gh pr edit <number> --add-label flash
gh pr merge <number> --squash --admin
```

This skips the smoke test and staging and goes straight to production. The image scan runs beside the deployment: if it fails, the release is already live, so fix it or run **Rollback production**. The tests, the secret scan, the backup, and the health check on the server still run. If the new version is unhealthy, the server restores the previous image, but production can be down for a few minutes.

The normal path is used instead when the change touches a migration, schema, or SQL file, when an earlier change has not reached production, or when the run is a re-run. Do not use it for authentication or payment changes. Staging keeps its old version until the next normal release.

The cache schema lives in `internal/store/store.go`, which this check does not recognise. Use the normal path when you change it.

### On the server

| Path | Content |
| --- | --- |
| `/opt/shipwatch` | Production Compose file and `.env` with the secrets |
| `/srv/platform-staging/shipwatch` | Staging Compose file and `.env` |
| `/opt/platform-cd/config/shipwatch/` | Trusted runtime configuration |
| `/var/www/vhosts/system/shipwatch.nexlabs.cloud/conf/vhost_nginx.conf` | Reverse proxy to port `8004` |
| `/var/lib/platform-status/status.json` | Written by `platform-cd-status.timer` |

The domain is a Plesk subdomain of `nexlabs.cloud` with PHP and proxy mode off and the Cloudflare origin certificate. The Compose files fix the subnets ([ADR-012](decisions.md#adr-012-fixed-small-subnets-for-the-compose-projects)). The executor does not copy Compose files, so a change to one must also be copied to the server.

uptime-monitor checks `https://shipwatch.nexlabs.cloud/healthz/data` every minute with the monitor **Shipwatch data**.

## Checks

| Check | Expected |
| --- | --- |
| `GET /healthz` | `200` |
| `GET /healthz/data` | `200`, or `503` when a main source is out of date |
| Timer of the exporter | Active, with a new `generated_at` every minute |

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Server applications are Unknown | Exporter timer, age of `status.json`, and the mount |
| Everything on GitHub is out of date | Token expiry and permissions, then the rate limit |
| Updates take minutes instead of seconds | Recent deliveries in the webhook settings on GitHub, then Cloudflare |
| No messages | The container log. `chat not found` means the owner has not pressed **Start** in the bot chat, or the chat ID is wrong. Then `SHIPWATCH_NOTIFY`, waiting rows in the outbox, and the bot token |
| A repository is missing on the public page | Its visibility. Unknown visibility is treated as private. |

## Repair

- **Damaged database:** stop the container, delete the file, and start again. It is loaded from GitHub.
- **Leaked GitHub token or webhook secret:** revoke it on GitHub first, then replace it on the server and restart.
- **Bad release:** use the *Rollback production* workflow, as for the other applications.

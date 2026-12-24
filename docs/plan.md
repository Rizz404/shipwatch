# Implementation Plan

What gets built and in which order. Each milestone ends with something that can be checked. Requirement IDs refer to the [PRD](prd.md).

## Confirmed choices

The owner confirmed these on 24 December 2026.

| Question | Choice |
| --- | --- |
| Database | A cache without backup ([ADR-006](decisions.md#adr-006-the-database-can-be-rebuilt)) |
| GitHub access | Fine-grained personal access token ([ADR-009](decisions.md#adr-009-fine-grained-personal-access-token)) |
| Interface language | English only at first |
| Telegram | A new bot, so it can be muted separately from Alertmanager |
| Monitoring Shipwatch itself | Yes, after the first release |

## Milestones

### M1: Collect

Load data from GitHub and work out release states. No pages yet.

- [x] Repository on GitHub with branch rules and CI from `platform-workflows`
- [x] Configuration, storage, and the 90-day retention job
- [x] GitHub client with `ETag`, paging, and rate limit handling
- [x] Sync for commits, runs, jobs, pull requests, alerts, workflow versions, and Vercel
- [x] Reader for `status.json`, using a sample file
- [x] Release rules
- [x] `shipwatch status` command that prints the result

**Covers:** H1, S2, W1, W2, data for the rest.
**Done when:** the command matches GitHub for all ten repositories, a second run mostly receives `304`, and tests cover every release state, including a replay of `lrc-translate` #66 as Held.

### M2: Show

- [x] Overview, repository, and pull request pages
- [x] Login with password and one-time code
- [x] Alert and staging pages for the owner, totals for visitors
- [x] Data age and source errors
- [x] `/healthz` and `/healthz/data`

**Covers:** O1–O4, P1, P2, Q1, Q2, S1, G1–G3, A1–A4, X3.
**Done when:** all pages work with plain styling, and the test that requests every public route finds no trace of a private repository.

### M3: Deploy

- [x] Status exporter with tests in `platform-infra`, installed by `install-cd.yaml`
- [x] Dockerfile, Compose files, and server registration
- [x] Domain, TLS, and first release through staging
- [x] Monitor for `/healthz/data` in uptime-monitor

**Covers:** X4.
**Done when:** the production version shown for all four server applications matches `active.json`, and stopping the exporter turns them Unknown within 6 minutes.

Deploying before notifications and design is deliberate. Real data shows early whether the rules are right.

### M4: React

- [x] Webhook endpoint, and webhooks in the five applications
- [x] Outbox and Telegram sender
- [x] Notification types that can be turned off

**Covers:** N1–N7, X1, X2.
**Done when:** a real release appears within 30 seconds, turning off a webhook still updates within 3 minutes, a restart repeats no message, and a simulated held release sends exactly one.

### M5: Visual design

- [x] Direction and design system with the Impeccable workflow, recorded in `DESIGN.md`
- [x] Phone and laptop layouts
- [x] History page with charts
- [x] Accessibility review

**Covers:** H2, H3, X5.
**Done when:** the design is approved by the owner, the pages work from 360 px, and the review has no open WCAG AA finding.

### M6: Release

- [x] Documents corrected to match the code
- [ ] README with screenshots
- [ ] Shipwatch added to its own monitored repositories, including the token (monitored since 24 December 2026; the token still needs the repository)
- [ ] Two weeks of use, then the [success check](prd.md#success)

## Work outside this repository

| Where | Change | Milestone |
| --- | --- | --- |
| `platform-infra` | Status exporter, timer, application registration, deployment records | M3 |
| Server | Directories, environment files, runtime configuration, virtual host | M3 |
| uptime-monitor | One new monitor | M3 |
| Five application repositories | One webhook each | M4 |
| CI/CD documentation | Mention Shipwatch and the exporter | M6 |

## Risks

| Risk | Response |
| --- | --- |
| Private data becomes public | Filter in the database layer, unknown means private, tests for every public route |
| Wrong or noisy messages | 5-minute delay for N1, one shared rule function, types can be turned off |
| Job names change in `platform-workflows` | Release states do not depend on job names. Names are only displayed. |
| Cloudflare blocks webhooks | Check deliveries in M4. Polling keeps the page correct meanwhile. |
| The project grows into a second Grafana | Compare each idea with the table in [PRODUCT.md](../PRODUCT.md#positioning) |

## Later ideas

Not planned. Each needs a real reason first.

- Rerun a failed run from the page
- GitHub App instead of a token
- Indonesian interface
- Weekly summary message
- Cost and usage of GitHub Actions minutes

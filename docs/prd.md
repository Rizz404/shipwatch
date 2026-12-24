# Product Requirements

What the first version must do and how we know it does. Audience and principles are in [PRODUCT.md](../PRODUCT.md).

A requirement is built when its box in the [plan](plan.md) is ticked.

## Problem

These happened on 23 and 24 December 2026:

- `lrc-translate` #66 passed staging but did not reach production. It was noticed the next day.
- Its staging environment stayed on for about seven hours.
- Pull requests were blocked by new CVEs in base images, not by their own changes.
- Repositories used different versions of `platform-workflows`.

Each fact was visible somewhere, but nothing brought them together or sent a message.

## Goal

The owner learns about a stuck release within 10 minutes without opening anything, and can see the state of every repository on one page.

## Monitored repositories

| Repository | Visibility | Kind | Updates |
| --- | --- | --- | --- |
| `lrc-translate` | Public | Application, server | Webhook |
| `portfolio-api` | Public | Application, server | Webhook |
| `inventory-api` | Public | Application, server | Webhook |
| `inventory-web` | Public | Application, server | Webhook |
| `my-own-portfolio` | Public | Application, Vercel | Webhook |
| `shipwatch` | Public | Application, server | Polling |
| `platform-workflows` | Public | Platform | Polling |
| `centralized-monitoring` | Public | Platform | Polling |
| `platform-infra` | Private | Platform | Polling |
| `centralized-monitoring-deployment` | Private | Platform | Polling |
| `platform-serverless-lab` | Private | CI reference | Polling |

Only applications have a production version. The others show CI, pull requests, alerts, and workflow version.

## Release states

Each application has exactly one state. `main` is the newest commit on the main branch. Rules are checked from top to bottom, and the first match wins.

| State | Rule | Needs action |
| --- | --- | --- |
| **Unknown** | The production version is missing or its source is out of date | Yes |
| **Up to date** | Production runs `main`, or the newest commit needs no release (see below) | No |
| **Releasing** | A release or promotion run for `main` is queued or running | No |
| **Rolled back** | The newest successful production change was a rollback | Yes |
| **Held** | Staging runs `main`, production does not | Yes |
| **Failed** | The release run for `main` finished without success | Yes |
| **Behind** | None of the above | Yes |

A commit that does not affect the application is merged without a release: the CI run on `main` succeeds with its `Delivery` job skipped. For such a run the state is **Up to date**, with a note, although production does not run `main`. The run is not a production change, so **Rolled back** and **Held** still take precedence.

`lrc-translate` #66 would have been **Held**. Vercel has no staging stage here, so `my-own-portfolio` cannot be Held or Rolled back.

## Functional requirements

### Overview

| ID | Requirement |
| --- | --- |
| O1 | Show every visible repository on one page, with those that need action first. |
| O2 | For each application, show the release state, the production commit, and how many commits it is behind `main`. |
| O3 | Show the age of the data for each source. Mark it as out of date when it passes the limit in the [architecture](architecture.md#freshness). |
| O4 | Every state, run, and pull request links to its page on GitHub. |

### Pipelines

| ID | Requirement |
| --- | --- |
| P1 | Show running pipelines with the current job, and recent runs per repository. |
| P2 | For a failed run, show the names of the failed job and step. |

### Pull requests

| ID | Requirement |
| --- | --- |
| Q1 | List open pull requests with one status: draft, conflict, failing, running, behind, or ready. |
| Q2 | Mark pull requests opened by Dependabot and allow filtering by them. |

### Security alerts

| ID | Requirement |
| --- | --- |
| S1 | When signed in, list open Dependabot alerts by severity with the package, CVE, and fixed version. |
| S2 | Say so when alerts are turned off for a repository, instead of showing zero. |

### Staging

| ID | Requirement |
| --- | --- |
| G1 | When signed in, show which staging environments are running and since when. |
| G2 | Mark staging that has run longer than 90 minutes. The server stops idle staging after about one hour, so a longer run means that cleanup failed or was blocked. |
| G3 | Mark an unfinished transaction, which blocks deployments until the operator resolves it. |

### Workflow versions

| ID | Requirement |
| --- | --- |
| W1 | Show the `platform-workflows` version each repository uses and whether a newer tag exists. |
| W2 | Mark a repository that mixes versions. |

### History

| ID | Requirement |
| --- | --- |
| H1 | Keep 90 days of `main` pipeline runs, and load existing history from GitHub on first start. |
| H2 | Chart weekly median duration and failure rate per repository. |
| H3 | Give each chart a text or table equivalent. |

Failure rate is the share of completed `main` runs that ended in failure or timeout. Cancelled runs are left out, and so are runs that skipped delivery on purpose, which also do not count towards the duration. GitHub lists only the latest attempt of a run, so a run that passed after a rerun counts as a success and is also counted as "needed a rerun".

### Notifications

| ID | Event | Sent when |
| --- | --- | --- |
| N1 | Release held or failed | The state lasts 5 minutes |
| N2 | `main` CI failed | A `main` run fails in a repository without a production version |
| N3 | New HIGH or CRITICAL alert | An alert is seen for the first time |
| N4 | Release succeeded | Production starts running a new commit |

| ID | Requirement |
| --- | --- |
| N5 | Send each event once, also after a restart. One failure never produces both N1 and N2. |
| N6 | Each event type can be turned off in the configuration. |
| N7 | A first start with an empty database sends nothing about events that already happened. |
| N8 | The bot answers `/status`, `/prs`, and `/alerts`, and suggests them after `/`. It only answers the configured chat. |

### Access

| ID | Requirement |
| --- | --- |
| A1 | Visitors see public repositories only. Names, counts, and totals never reveal that private ones exist. |
| A2 | Visitors see alerts as one total per severity and staging as one number, both for public repositories only. |
| A3 | The owner signs in with a password and a one-time code. |
| A4 | There is no action that changes GitHub or the server. |

## Quality requirements

| ID | Requirement |
| --- | --- |
| X1 | A change appears within 30 seconds for webhook repositories and within 3 minutes for the others. |
| X2 | If webhooks stop arriving, those repositories still update within 3 minutes. |
| X3 | If GitHub or the server data is unavailable, pages still load and show the last known data with its age. |
| X4 | Memory stays under 128 MB. |
| X5 | Pages work from 360 px wide and meet WCAG 2.2 AA. |

## Success

After two weeks in use:

- No held or failed release was found by accident before a message arrived.
- No message was wrong, and none was muted because of noise.

## Out of scope for the first version

- Deploying, rolling back, merging, or rerunning from the page
- Storing or searching logs
- Server metrics and uptime checks
- Several users or roles
- Repositories outside the table above

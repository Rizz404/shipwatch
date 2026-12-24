# Product

Who Shipwatch is for and how it should behave. Testable requirements are in the [PRD](docs/prd.md).

## Users

| User | Needs | Access |
| --- | --- | --- |
| **Owner**, who runs all the repositories alone | Know within a minute whether anything needs attention, from a laptop or a phone | Signed in |
| **Visitor**, such as a recruiter or another developer | Understand how the projects are released and see that it works | Public page |

The owner comes first. When the two conflict, the daily tool wins over the showcase.

## Purpose

Answer three questions, in this order:

1. Is everything on `main` running in production?
2. If not, what is stopping it?
3. What will block the next release?

## Positioning

Shipwatch connects information that already exists. It does not replace the tools that own it.

| Question | Tool |
| --- | --- |
| What does the log say? | GitHub Actions |
| Is the server healthy? | Grafana |
| Does the website answer? | uptime-monitor |
| Did my change ship, and if not, why? | **Shipwatch** |

## Principles

1. **Problems first.** Anything that needs action is at the top. Healthy items stay quiet.
2. **Say what is unknown.** Old or missing data is labelled, never shown as healthy.
3. **Every problem links to where it is fixed**, usually a GitHub run or pull request.
4. **Look, do not touch.** Shipwatch cannot deploy, roll back, merge, or rerun.
5. **Private by default.** If the visibility of something is uncertain, visitors do not see it.
6. **Few messages.** A notification is worth sending only if it could change what the owner does next.

## Voice

Plain and specific. Name the thing, the state, and the reason.

| Write | Avoid |
| --- | --- |
| Held: staging passed, production was not updated | Deployment error |
| Last updated 14 minutes ago | Data may be outdated |
| Failed at "Enforce vulnerability policy" | Something went wrong |

## Accessibility

- Status is never shown by color alone. It always has text.
- All pages work with a keyboard and at 200% zoom.
- Charts have a text or table equivalent.
- Motion respects the reduced-motion setting.

## Visual design

Highway wayfinding in charcoal, chosen by the owner. A release is drawn as a route that shows where it stopped. Tokens and components are in [DESIGN.md](DESIGN.md).

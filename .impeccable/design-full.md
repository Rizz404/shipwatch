---
name: Shipwatch
description: Highway wayfinding for releases. Charcoal sign, warning yellow, service blue.
colors:
  shell: "#1f2429"
  on-shell: "#ffffff"
  warn-fill: "#ffc72c"
  warn-ink: "#231a00"
  warn-text: "#7a4b00"
  go-fill: "#0b5fa5"
  go-ink: "#ffffff"
  link: "#005c99"
  focus: "#0b5fa5"
  bad-fill: "#b3261e"
  bad-ink: "#ffffff"
  bad-text: "#a1201a"
  ok: "#0a6847"
  idle: "#5f676f"
  ground: "#eff0f1"
  surface: "#ffffff"
  ink: "#171b1f"
  muted: "#4a525a"
  line: "#c8cdd2"
  shell-dark: "#15191d"
  warn-text-dark: "#ffd45c"
  go-fill-dark: "#8cc8ff"
  go-ink-dark: "#04213a"
  link-dark: "#8cc8ff"
  focus-dark: "#8cc8ff"
  bad-fill-dark: "#ff9086"
  bad-ink-dark: "#2b0300"
  bad-text-dark: "#ff9f96"
  ok-dark: "#6fd6a8"
  idle-dark: "#969ea6"
  ground-dark: "#0e1012"
  surface-dark: "#171a1e"
  ink-dark: "#eceef0"
  muted-dark: "#abb2b9"
  line-dark: "#333a41"
typography:
  headline:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 800
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  title:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 800
    lineHeight: 1.2
  name:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 800
  body:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
    fontFeature: "tnum"
  meta:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
  label:
    fontFamily: "Overpass, system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 800
    lineHeight: 1.4
  mono:
    fontFamily: "Overpass Mono, ui-monospace, monospace"
    fontSize: "0.9em"
    fontWeight: 400
rounded:
  plate: "6px"
  control: "8px"
  panel: "12px"
spacing:
  xs: "0.25rem"
  sm: "0.5rem"
  md: "0.75rem"
  lg: "1rem"
  xl: "1.5rem"
  2xl: "2rem"
components:
  plate-ok:
    textColor: "{colors.ok}"
    typography: "{typography.label}"
    rounded: "{rounded.plate}"
    padding: "0.0625rem 0.5rem"
  plate-warn:
    backgroundColor: "{colors.warn-fill}"
    textColor: "{colors.warn-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.plate}"
    padding: "0.0625rem 0.5rem"
  plate-bad:
    backgroundColor: "{colors.bad-fill}"
    textColor: "{colors.bad-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.plate}"
    padding: "0.0625rem 0.5rem"
  plate-go:
    backgroundColor: "{colors.go-fill}"
    textColor: "{colors.go-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.plate}"
    padding: "0.0625rem 0.5rem"
  plate-unknown:
    textColor: "{colors.muted}"
    typography: "{typography.label}"
    rounded: "{rounded.plate}"
    padding: "0.0625rem 0.5rem"
  nav-link:
    textColor: "{colors.on-shell}"
    rounded: "{rounded.plate}"
    padding: "0 0.625rem"
    height: "44px"
  nav-link-current:
    backgroundColor: "{colors.on-shell}"
    textColor: "{colors.shell}"
    rounded: "{rounded.plate}"
  button-primary:
    backgroundColor: "{colors.shell}"
    textColor: "{colors.on-shell}"
    rounded: "{rounded.control}"
    height: "44px"
  filter:
    textColor: "{colors.link}"
    rounded: "{rounded.control}"
    padding: "0 0.875rem"
    height: "44px"
  filter-current:
    backgroundColor: "{colors.shell}"
    textColor: "{colors.on-shell}"
    rounded: "{rounded.control}"
  input:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0 0.75rem"
    height: "44px"
  row-list:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.panel}"
    padding: "0.875rem 1rem"
---

# Design System: Shipwatch

## Overview

**Creative North Star: "Rambu Jalan"**

Rambu Jalan is highway wayfinding. A release is a route from main to production, and the page shows where it stopped. The page reads like a road sign: a charcoal header with a white legend, state plates, and short plain words.

The owner chose this direction from three, then chose the charcoal theme ("Arang") over blue, purple and brown. Green was rejected as a theme. It appears only for a healthy state.

The interface is in English. It follows the system light or dark setting.

**Key Characteristics:**
- Problems are loud. Healthy items stay quiet.
- Every state has a word. Color, border and shape repeat it.
- Flat rows on a neutral ground.
- One type family, drawn from highway lettering.

## Colors

A neutral ground, a charcoal sign, and four signal colors that each mean one thing. Each token has a `-dark` partner for the dark scheme. `warn-fill`, `warn-ink` and `on-shell` are the same in both.

### Primary
- **Arang Charcoal** (`shell`): header, current filter, primary button. Also the favicon tile.
- **Sign White** (`on-shell`): legend on charcoal and the current navigation tab.

### Secondary
- **Warning Yellow** (`warn-fill`, `warn-ink`, `warn-text`): held, behind and other states that need a look. `warn-text` is the readable version on light ground. Yellow is also the text selection color and the focus ring in the header.
- **Service Blue** (`go-fill`, `go-ink`, `link`, `focus`): releasing and running. Links and focus rings use the same family.

### Tertiary
- **Stop Red** (`bad-fill`, `bad-ink`, `bad-text`): failed, critical, high, and failure chart bars.
- **Healthy Green** (`ok`): a passing state or a completed stop.

### Neutral
- **Ground** (`ground`) and **Surface** (`surface`): page and row panels.
- **Ink** (`ink`) and **Muted** (`muted`): text and secondary text.
- **Line** (`line`): dividers and the route not yet travelled.
- **Idle Grey** (`idle`): unknown and quiet stops, input borders, duration bars.

### Named Rules
**The Healthy Green Rule.** Green means healthy. Never use it for brand, decoration, links or buttons.

**The Word First Rule.** Status is never shown by color alone. It always has text.

## Typography

**Display and Body Font:** Overpass (with system-ui)
**Mono Font:** Overpass Mono (with ui-monospace)

Both are served by the app. Overpass is drawn from Highway Gothic. Figures are tabular on every page.

### Hierarchy
- **Headline** (800, 1.75rem, 1.2): the page title. On the overview it is the answer itself.
- **Title** (800, 1.1875rem, 1.2): section headings.
- **Name** (800, 1.0625rem): repository or item name at the head of a row.
- **Body** (400, 1rem, 1.5): text, at most 70ch wide.
- **Meta** (400, 0.875rem): age, counts, table headers, footer. Muted.
- **Label** (800, 0.8125rem, 1.4): state plates, sentence case.
- **Mono** (400, 0.9em): commit hashes, workflow tags, and `main` in headings and notes.

Weight 600 marks navigation, controls, summaries and warning lines.

## Layout

One centered column, at most 70rem, with 1rem side padding. The header aligns to the same column.

Content is stacked sections of rows. From 52rem, a repository row has two columns: text on the left, the route (at most 28rem) on the right. Below that the route stacks under the text. At 40rem and below, the navigation moves to its own full-width line with smaller text. Charts and fact lists use auto-fit grids (minimum 16rem and 10rem). Wide tables scroll inside their own panel.

The overview order is fixed: the answer, what needs attention, what is running, what needs no action, then totals and data ages.

Navigation, buttons, filters and inputs are at least 44px tall. Smaller link targets are at least 24px.

## Elevation & Depth

The system is flat. There are no drop shadows. Depth comes from the surface color against the ground and from 1px `line` borders. In dark mode the header gets a bottom line, and charcoal buttons invert to `ink` on `ground` so they stay visible.

`box-shadow` only draws rules: the inner rule of a filled plate and the outer ring of a stopped stop.

## Shapes

Gently rounded, like sign plates: 6px for plates and navigation, 8px for controls, 12px for row panels. Borders are 2px on plates, filters and inputs, and 1px on panels.

Shape carries meaning on the route. A circle is a normal stop. A larger square is where the release stopped or failed. A dashed outline means unknown.

## Components

### State plates
Short words on a sign plate. 2px border, label type, no wrapping.
- **Healthy:** green outline and text.
- **Attention:** yellow fill with an inner rule.
- **Failed:** red fill with an inner rule.
- **In progress:** blue fill with an inner rule.
- **Unknown or inactive:** dashed grey outline, muted text.

A plate inside a link brightens on hover. In totals, a zero count is plain meta text with no plate.

### Route strip
The signature component. An ordered list of stops (main, staging, production; no staging stop without a server). Each stop has a marker, a name, a state word and, when known, a commit link.
- **Completed:** filled green circle and solid green line.
- **Releasing:** blue ring, with blue dashes that move (0.9s, linear).
- **Stopped:** larger yellow square, yellow striped line, state word in bold `warn-text`.
- **Failed:** larger red square, red striped line, state word in bold `bad-text`.
- **Unknown:** dashed grey circle.
- **Quiet:** in "No action needed", smaller grey markers and thin grey lines.

Movement stops with reduced motion and when updates are paused.

### Row lists
One bordered panel per section, rows divided by 1px lines. A row starts with the name and its plates, then the reason, then meta. Tables use the same panel.

### Navigation
Charcoal header, white 600 text. Hover is 14% white. The current page is a white plate with charcoal text.

### Buttons and filters
- **Primary:** solid charcoal, 800 weight. Brightens on hover.
- **Quiet (header):** transparent with a 2px half-white border.
- **Filter:** 2px `line` border. The current one is solid charcoal.

### Inputs
2px `idle` border on `ground` fill, 8px radius, 44px tall, label above.

### Charts
Plain SVG bars by week on a 2px baseline. Grey for duration, red for failure rate. Each chart has a text label and a table behind a disclosure.

## Do's and Don'ts

### Do:
- **Do** put anything that needs action first, and keep healthy items quiet.
- **Do** write the state in words and link to where it is fixed.
- **Do** label old or missing data as out of date or unknown.
- **Do** use a 3px `focus` outline with 2px offset, yellow on the header.
- **Do** keep the reduced-motion and forced-colors rules for new components.

### Don't:
- **Don't** use green for anything but a healthy state.
- **Don't** build a grid of status cards with colored dots.
- **Don't** show unknown data as healthy.
- **Don't** add drop shadows to panels or controls.
- **Don't** animate anything that is not in progress.

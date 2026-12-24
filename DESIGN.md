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

<!-- impeccable:design-map -->
Name: Shipwatch
Colors: primary: shell #1f2429; secondary: warn-fill #ffc72c; tertiary: bad-fill #b3261e; neutral: idle #5f676f; primary: on-shell #ffffff; primary: shell-dark #15191d; secondary: warn-ink #231a00 (+28 more in the sidecar)
Fonts: Overpass (headline, title, name, body, meta, label); Overpass Mono (mono)
Spacing: xs 0.25rem, sm 0.5rem, md 0.75rem, lg 1rem, xl 1.5rem, 2xl 2rem
Radius: plate 6px, control 8px, panel 12px
North Star: "Rambu Jalan"
Rules:
- The Healthy Green Rule. Green means healthy.
- The Word First Rule. Status is never shown by color alone.
Don't:
- Don't use green for anything but a healthy state.
- Don't build a grid of status cards with colored dots.
- Don't show unknown data as healthy.
- Don't add drop shadows to panels or controls.
- Don't animate anything that is not in progress.
Do:
- Do put anything that needs action first, and keep healthy items quiet.
- Do write the state in words and link to where it is fixed.
- Do label old or missing data as out of date or unknown.
- Do use a 3px `focus` outline with 2px offset, yellow on the header.
- Do keep the reduced-motion and forced-colors rules for new components.
Full: .impeccable/design-full.md (read a section when you need its detail)

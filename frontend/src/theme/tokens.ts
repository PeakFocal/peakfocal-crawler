// SPDX-License-Identifier: Apache-2.0
// Design tokens of the desktop app: the brand guideline v1.1
// (14 Dec 2026), dark theme. It began as values sampled from the mockups in
// docs/mockups (20 Nov 2026), which are a visual reference, not a pixel spec; src/styles.css exposes the same
// values to Tailwind as theme variables (keep the two in step; a test
// checks it).

export const colors = {
  /** App background (mockups 01-05). */
  bg: "#0e1013",
  /** Panels: top bar, navigation, inspector, status bar, cards. */
  surface: "#15181d",
  /** Raised controls (secondary buttons) and row dividers. */
  raised: "#1d2129",
  /** Selected navigation entry, hovered rows. */
  selected: "#262b35",
  /** Borders and panel dividers. */
  border: "#2b303a",
  /** Body text. */
  text: "#e6e8eb",
  /** Paragraphs and secondary text. 9.1:1 on surface. */
  textSecondary: "#b4bac3",
  /** Captions, labels, hints, table headers. 5.7:1 on surface. */
  muted: "#8a929d",
  /** Inactive text only (an unavailable tab). Under 3:1: never carries information. */
  inactive: "#4a505b",
  /** Outline buttons and dashed "planned" lines. */
  lineStrong: "#4a505b",
  /** The one accent: primary buttons, focus, selected row edge. */
  accent: "#c8f169",
  /** Hover state of a lime button. */
  accentHover: "#d9f78f",
  /** Text and icons on a lime fill. About 14:1. */
  accentInk: "#0e1013",
  /** Text that means the accent: lime on this dark theme. */
  accentText: "#c8f169",
  /** Tinted accent background: selected row, active chip, chosen option. */
  accentSoft: "#222b14",
  /** Status colours (2xx, 3xx, warnings, 4xx/5xx and errors), each with a soft background for chips. */
  ok: "#6fd39a",
  okSoft: "#17261c",
  info: "#82a8f5",
  infoSoft: "#1a2440",
  warn: "#f0a85a",
  warnSoft: "#3a2c14",
  error: "#f07a7a",
  errorSoft: "#3a1c1c",
} as const;

export const fonts = {
  ui: '"Inter Variable", system-ui, sans-serif',
  heading: '"Space Grotesk Variable", "Inter Variable", system-ui, sans-serif',
  mono: '"JetBrains Mono Variable", ui-monospace, monospace',
} as const;

/** Grid geometry. The row height is fixed so windows map to offsets. */
export const grid = {
  rowHeight: 30,
  headerHeight: 34,
} as const;

// SPDX-License-Identifier: Apache-2.0
// Design tokens of the desktop app, sampled from the five mockups in
// docs/mockups (20 Nov 2026) at their native 2880 px width. The mockups are
// the visual reference, not a pixel spec; src/styles.css exposes the same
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
  /** Secondary text, labels, hints. */
  muted: "#808893",
  /** The one accent: primary buttons, focus, selected row edge. */
  accent: "#c8f169",
  /** Text on the accent. */
  onAccent: "#0e1013",
  /** Tinted accent background: selected row, active chip, chosen option. */
  accentSoft: "#222b14",
  /** Status colours (2xx, 3xx, warnings, 4xx/5xx and errors). */
  ok: "#6fd39a",
  info: "#82a8f5",
  warn: "#f0a85a",
  error: "#f07a7a",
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

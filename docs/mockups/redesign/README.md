# Shell redesign mockups

Four static mockups for ADR 0022 (rail and second column), drawn on 19 Dec 2026. Open the `.html` files in a browser at a width of 1440 px. They load their fonts from Google Fonts; without a connection the browser falls back to system fonts. The sample site `ledgerline.example` and all numbers are fake.

| File | State |
| --- | --- |
| `1-rail-and-column.html` | The rail and the second column, Findings open |
| `2-column-collapsed.html` | The second column hidden; the rail stays; a breadcrumb shows the place |
| `3-column-peek.html` | The column collapsed, shown over the page while a rail item is hovered or focused |
| `4-sidebar-hidden.html` | Rail and column hidden; a tab on the left edge brings them back |

These show the app with one area (Crawler). They are a reference for layout, spacing and behaviour, not a pixel spec. The tokens are those of `frontend/src/theme/tokens.ts`.

# Shell redesign mockups

Five static mockups for ADR 0022 (rail and second column), drawn on 19 Dec 2026. Open the `.html` files in a browser at a width of 1440 px. They load their fonts from Google Fonts; without a connection the browser falls back to system fonts. The sample site `ledgerline.example` and all numbers are fake.

| File | State |
| --- | --- |
| `1-rail-and-column.html` | The rail and the second column, Issues open |
| `2-column-collapsed.html` | The second column hidden; the rail stays; a breadcrumb shows the place |
| `3-column-peek.html` | The column collapsed, shown over the page while a rail item is hovered or focused |
| `4-sidebar-hidden.html` | Rail and column hidden; a tab on the left edge brings them back |
| `5-locked-pro-item.html` | The locked Pro item selected: the static "What Pro adds" page, no second column |

These show the app with one area (Crawler) and the locked Pro item. They are a reference for layout, spacing and behaviour, not a pixel spec. The tokens are those of `frontend/src/theme/tokens.ts`.

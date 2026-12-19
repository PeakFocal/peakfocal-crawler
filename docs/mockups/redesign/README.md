# Shell redesign screens

Screenshots of the new shell (ADR 0022, rail and second column), taken on 20 Dec 2026 from the real front end of this branch, rendered in headless Chrome at 1440 by 900 px. They replace the five static mockups of 19 Dec 2026, which are still in the git history (commit `04dd020`).

The data is fake: the front end runs against the test fake of the desktop API (`frontend/src/test/fakeApi.ts`) with a sample site, `ledgerline.example`, whose rows are made up in a throw-away entry that is not committed, so the top bar ("0 crawled", a Continue button) does not match the 482 rows and the "Complete" status bar. They were not taken in the Wails window.

| File | State |
| --- | --- |
| `1-rail-and-column.png` | The rail and the second column, All URLs open |
| `2-column-collapsed.png` | The second column hidden; the rail stays; a breadcrumb shows the place |
| `3-column-peek.png` | The column collapsed, shown over the page while the rail item is hovered or focused (it covers the left of the URL list) |
| `4-sidebar-hidden.png` | Rail and column hidden; a tab on the left edge brings them back |
| `5-locked-pro-item.png` | The locked Pro item selected: the static "What Pro adds" page, no second column |

To take them again, mount `App` with the fake API and a sample site in a small throw-away entry served by Vite, set the shell state you want (`createShellStore({ columnState, railHidden, areaId })`; for the peek, `store.setState({ peekId: "crawler" })` after the column is collapsed) and run `google-chrome-stable --headless=new --window-size=1440,900 --virtual-time-budget=12000 --screenshot=out.png URL`.

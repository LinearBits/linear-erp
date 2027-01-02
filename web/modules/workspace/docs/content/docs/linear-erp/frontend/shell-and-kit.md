---
sidebar_position: 3
---

# Shell, PageKit & Design System

Every ERP screen shares a cohesive shell, responsive layout kit, and token palette designed for dense operational workflows, keyboard speed, RTL support (`dir="rtl"`), and print readiness.

## Page Frame (`ErpPage`)

`ErpPage` (`web/apps/erp/components/ErpPage.tsx`) renders the unified screen header (`bg-studio` over a hairline border) with:

- **Eyebrow & Icon Tile**: Module category hue (`data-erp-hue` via `hueForCategory`), monochrome card art (`AppCardArt`), title (`h1`), and optional subtitle.
- **Contextual Docs Button**: `moduleDocsHref(screen.moduleId, screen.path)` (`web/apps/erp/kit/moduleDocs.ts`) links every screen directly to its guide in `/erp/docs`.
- **View Options (`ViewOptions.tsx`)**: Quick switches for **Density** (`Compact`, `Comfortable`, `Spacious` via `Shift D`), **Page width** (`Full width`, `Centered` via `Shift W`), **Page descriptions**, **Summary tiles** (`Shift K`), **Focus mode** (hides sidebar via `Shift F`), **Expand/Collapse all**, and **Reset layout**.
- **Pinning (`PinButton`)**: Pins or unpins the current screen in the workspace-scoped sidebar rail.

## Layout Kit (`PageKit`)

Screens compose `@erp/components/PageKit` instead of hand-rolling spacing or grids:

- `ErpSection` / `ErpPanel`: Collapsible titled containers with `count`, `description`, `actions`, `domId` hash auto-expansion, `landmark` semantics, and flush table nesting.
- `ErpToolbar`: Sticky-capable (`sticky`, `sticky="bottom"`, `sticky="below"`) bar aligning `start` filters and `end` actions, automatically publishing `--erp-sticky-offset` for inspectors.
- `ErpGrid`, `ErpColumns`, `ErpStack`: Responsive auto-fit card grids, multi-column splits (`from="sm|md|lg|xl"`), and density-scaled vertical rhythm.
- `SplitView`: Main workspace with a collapsible sticky inspector, focus return on toggle, and URL-backed state.
- `DataTable`, `ErpBoard`, `PeriodStepper`, `StatTile`, `Sparkline`, `KpiRow`, `ReportCsvButton`, `RefPicker`: Standard tables with tabular numbers (`erp-num`), Kanban boards with accessible "Move to" controls, period steppers with `,`/`.`/`t` shortcuts, CSV/TSV/JSON/clipboard exports, and top-layer popover pickers.

## Color & Typography Semantics

- **Hue Accents (`styles/erp-palette.css`)**: Neutral studio surfaces with semantic category accents — **Green** for Customers, Finance, and Automation; **Blue** for Overview, Operations, and Workspace; **Yellow** for Sales and People.
- **Status & Tone Dots (`TONE_RULE`, `CHIP_TONE`)**: Reserved for `good`, `warn`, `bad`, and `accent` semantic states.
- **Synced Preferences (`useErpPrefs`, `useScreenPref`)**: Stored locally for instant paint and synchronized to PostgreSQL via `/api/extension-storage/erp-prefs/preferences.v1`.

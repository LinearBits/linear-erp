# Linear ERP (`/erp`)

The linear-erp tenant frontend, mounted as LinearBits' isolated ERP workspace suite (`/erp`
overview, `/erp/workspace` home, mode-scoped `ErpSidebarContent` on ERP routes and `TechPrepRail`
on Learn/Jobs rails, and workspace onboarding for users without a company workspace yet): Learn's
design primitives and tokens, Learn's auth, Learn's React Flow setup. The ERP API is the in-process
runtime (`backend/erp` here, mounted by the host's `backend/internal/app/subsystem_erp.go`), so
`/erp` talks to the same origin as the rest of LinearBits.

The shared rail is announced as **Workspace sidebar** in Learn, Jobs, and ERP. Its navigation
landmark is **Workspace apps**, and the phone drawer opens as **Workspace navigation**.

The **app launcher** draws the same module registry as a grid of icon tiles
(`shell/AppLauncher.tsx`, fed by `shell/launcherApps.ts`). It appears twice: as the **Apps** page at
`/erp/apps` (linked from workspace Home and from the ⌘K palette's **Apps** command), and as the
**Apps** button beside the brand in the shell header (`shell/AppLauncherMenu.tsx`) on every Learn,
Jobs and ERP page and in the admin console, which the host mounts through `AppLauncherEntry`. A tile
opens its app in place; a host that must check before leaving (the admin console's unsaved-changes
guard) passes `onOpen`. An ERP app appears in the launcher once `make menu` has read its `module.ts`
(the host's own modules appear directly); there is no launcher list to edit.

- **Who sees what.** Guests see only the apps that open without a sign-in wall. Administrators also
  get the Admin console and Platform Admin tiles. The Apps page lists the apps the viewer cannot
  open yet under the reason (a company workspace is needed, or the workspace has the app off) with
  the way to get them; **Manage apps** opens Settings → Apps for those who may change it.
- **Pinned and recent.** A tile's pin button, or `P` on a focused tile, keeps the app in a
  **Pinned** row; the apps the viewer opened last sit in **Recent**. Both live in `useErpPrefs`
  (`pinnedApps`, `recentApps`), so they follow the account across devices.
- **Search.** Accent- and case-insensitive, every word must match, best match first: title, then a
  screen inside the app (the tile then opens that screen), then category and description. Enter
  opens the first match.
- **Keyboard.** The tiles are one Tab stop; arrows, Home and End move between them. The header menu
  keeps Tab inside itself and Escape returns focus to the button.

`/` is the LinearBits Tech Prep landing page. Linear ERP opens at `/erp`
(`shell/public/PublicSitePages.tsx` rendering `PublicHomePage`), keeping its SEO and navigation
scoped to the ERP product suite. Signed-in business workspace home opens at `/erp/workspace`, while
Tech Prep workspaces mount at `/learn` and `/jobs` (leaving the workspace sidebar focused on
`TechPrepRail` outside `/erp/*`).

The ERP rail keeps pinned screens above the app tree. With focus enabled, the open app comes
first. Select an app name to visit it or its arrow to preview its screens in place. Named groups
and **Records** fold independently and show the number of visible destinations. The screen filter
searches across accessible apps, including folded categories. Use the arrow keys to move through
matches, Enter to open one and Escape to clear the filter.

The header owns the workspace and company pickers, active screen and pin control
(`ErpHeaderContext` via `AppHeaderContextPortal`), the launcher, record creation and approvals.
**Recent screens** lists accessible screens in this workspace, excluding the current screen and
pins. **Quick calculator** applies a discount before tax, rounds each step to two decimal places
and lets you copy the total. Closing the calculator clears the entries. Below 1024px, both tools
are in **Workspace actions** alongside creation and approvals. On phones the launcher and company
picker move into the drawer. Keyboard shortcuts live in the footer Help popover.

## Session

There is no separate ERP sign-in, SSO handoff code, or in-memory ERP JWT. The LinearBits session
cookie is the single root of trust:

1. `GET /api/erp/workspaces` lists the company ERP workspaces the signed-in LinearBits account can
   open (`backend/internal/domains/enterprise/erpbridge`). Profile edits and admin updates push
   display-name sync to `SyncPadProfile` so Pad and ERP identities stay in lockstep.
2. `WorkspaceGate` selects the active `{ tenantId, companyId }` scope (`@erp-platform/api/session`)
   and remembers it per LinearBits account in the browser, or shows company workspace onboarding
   (pending invitations + create workspace) alongside ERP standalone tools when the user has zero
   company workspaces. `/erp?tenant=<id>&company=<id>` deep-links a workspace. Shell `⌘K` search
   (`GlobalSearch`) and `NotificationCenter` are scoped to the active product mode (showing ERP
   entities, documents, and ERP alerts in `/erp/*` while Learn and Jobs surface only their own
   items).
3. `/api/v1/*` calls send `credentials: 'include'` (the Pad session cookie directly) with
   `X-Tenant-ID` / `X-Company-ID` scope headers, plus `Idempotency-Key` on writes.
   `backend/erp/session_auth.go` resolves the Pad session -> ERP identity/company/role in-process.
   Platform owners and `erp-platform` delegates also reach the platform console at `/admin/erp`
   (`/api/platform/*`, `/api/v1/platform/*`) with their LinearBits session cookie (`view` read-only
   vs `manage` read-write); `/erp/platform` redirects there.

People never get a second ERP credential:

- `/erp/accept-invite?token=` (and the older root `/accept-invite?token=` links, redirected) signs
  the visitor in with LinearBits, then joins the workspace in one click through
  `GET /api/erp/invitations/by-token` and `POST /api/erp/invitations/accept-token`. The invitation
  email must match the account's verified email. In Access → People, an administrator who can grant
  every invited role can renew a waiting or expired invitation and copy its replacement link. The
  earlier link expires immediately. Expired invitations do not appear in the recipient’s workspace
  picker.
- The workspace list shows a workspace its owner deleted until the date it can be restored, and
  brings it back through `POST /api/erp/workspaces/restore`.
- `/erp/customer-signup` opens the LinearBits sign-up and continues to `/erp/onboarding`. With
  `?company=` its reader is a business's customer, and it says they need no account.
- A company's own customers need no account. `/erp/book/<link>`, `/erp/shared#<token>` (one
  document), `/erp/my/<link>` (a customer's own page, opened by a one-time link in an email),
  `/erp/order/<link>` (a restaurant's menu) and `/erp/order/status#<token>` (one order from it) are
  drawn by `shell/public/CompanyPage.tsx` in the company's name; the host leaves its header, search,
  sign-in and notices out for those addresses (`web/src/shell/companyPage.ts` in linear-bits). Add a
  new page of this kind to both.
- The bootstrap's `authMode` is `linearbits` when embedded. In that mode the Access SSO, Sessions
  and two-step pages are read-only (saved policies are kept but not applied), password reset tools
  are hidden, and the server answers them with `409 managed_by_linearbits`.

## First company setup

An eligible, verified user creates a company workspace at `/erp/workspaces`. Its declared country
selects the available accounting and tax defaults. Currency and time zone can be specified before
provisioning. The new company opens Settings → Getting started, where each step reads the company's
data and links to the existing form. App selection, opening stock, and invitations are optional. An
issued sales invoice or completed till sale counts as the first sale. The owner can leave for the
workspace home and return through Settings → Getting started.

`/erp` stays open when the ERP runtime is not mounted (the derived `erp` flag is off): the public
site and personal modules work, and company screens show a "not available yet" notice without
calling `/api/v1`. Learn and Jobs pages listed in the rail through `page.appHref` are canonical;
their `/erp/<module>/<page>` aliases redirect so Learn's route guards and plan gates apply.

One rule decides each step, so the workspace list, the API, and the screens always agree:

- **Who may enter:** `PadIdentity.AccessError` (`backend/erp/pad_identity.go`) admits a member to
  both `/api/erp/*` and `/api/v1/*`. `erpbridge.NewPadSessionResolver` maps the LinearBits profile
  to it.
- **Which account:** a member holds one ERP account per workspace (`workspaceAccounts`,
  `backend/erp/bridge_workspaces.go`). A request naming no workspace acts only as an account in
  none, never as an ERP platform operator's.
- **Which roles:** `workspaceRole` (`backend/erp/workspace_role.go`) uses ERP's own sign-in rule:
  every grant in effect for the workspace and company, the strongest first.
  `/api/v1/bootstrap/context` reports the strongest as `role` (screens read it with `useErpRole()`)
  and all of them as `roles`, never the workspace list. What each role allows
  [adds up](../../../docs/ARCHITECTURE.md#several-roles). `hiddenFields` and `readOnlyFields` name
  what the roles [keep back](../../../docs/ARCHITECTURE.md#rules-on-a-role): entity lists, forms and
  record sheets leave those out by themselves, and a screen of its own asks `useFieldShown()`
  (`hooks/useRoleView.ts`). `useOwnBranches()` there lists the branches somebody is held to. The
  server still authorizes every call.
- **Operator routes:** `platformPathPrefixes` in `session_auth.go` lists the routes that act as the
  operator. Add a prefix there when ERP mounts another operator surface.

Resolved sessions are cached for 10 seconds per member. Joining a workspace or creating one clears
that member's entries at once (`sessionClaimsCache.forget`).

## Layers

`scripts/check-arch.mjs` (`make web-arch`) enforces this graph. Each layer may import those above it
in the table:

| Layer         | Holds                                                                                                                                                                                                                     |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `erpPaths.ts` | Canonical `/erp/*` path builders                                                                                                                                                                                          |
| `platform/`   | HTTP: the bridge (`bridgeApi.ts`), the live socket (`wsClient.ts`) and the public site API; the one ERP client (entities, functions, bootstrap), session, `useErpResource` and platform API live in `@erp-platform/api/*` |
| `kit/`        | Pure ERP helpers: entity formatting, field/sort mirrors, CSV export, saved views                                                                                                                                          |
| `hooks/`      | Session, permissions, currency, `useErpPrefs`                                                                                                                                                                             |
| `components/` | ERP screens' building blocks on `@linearbits/sdk/ui`: `ErpPage`, the `PageKit` layout kit, `ViewOptions`, `DataTable`, `Sheet`, `EntityTablePage`                                                                         |
| `shell/`      | Module registry (discovers `web/modules/*/*/module.ts`), routes, unified `PlatformSidebar`, workspace gate and picker                                                                                                     |

ERP domain modules live in `web/modules/` in this checkout. The host uses
`web/src/modules/<domain>/<id>/`, where `<domain>` is the manifest `category` in lower case
([domain map](https://github.com/LinearBits/linear-bits/blob/main/docs/MODULES.md#platform-module-domains)).
`web/apps/erp/` never statically imports any module folder, and sibling modules never import one
another.

## Workspace layouts

The expanded Studio rail lets users jump to a visible suite group, clearing the screen filter and
expanding a folded group. Home's Overview uses the same permissions as the launcher for module,
screen and pin counts. Use the shared `EntityTablePage` for record lists. The `?view=review` layout
pairs the filtered queue with the selected record, keeping row actions and permissions in the owning
module. Approval screens start in Review and keep their list view.

On Home, press `/` to find a screen. Choose a category to narrow the directory and search. Press
Enter to open the first result or pin a screen directly from its result. Escape clears the search
and category.

In Dashboard → Advisors, search by a finding or example, select a business area, and export the
visible findings. A failed check appears in the dashboard widget and the detailed report.

In Timesheets → Weekly grid, step through the selected pay period. **Fill blank workdays** skips
weekends, logged days, and days with typed hours. Pending hours stay with the selected sheet when
you switch sheets. The logged total uses the same counted entries as payroll.

In Benefits, search plan names, providers, or codes. The annual projection multiplies current
monthly costs by 12. The table footer and export cover the visible plans.

In Knowledge, jump to an article heading or search within the article. Use Enter and Shift+Enter to
move between matching text blocks. Copy the article link to open it in the same company.

When PriceTag Studio detects a conflict, **Compare & merge** lets you search changes and show just
the items changed in both copies. **Reset choices** restores the initial selections. When keeping
both labels and products, each label stays linked to its own product copy. If a newer cloud version
arrives while a closed project has a pending upload, the project list keeps the local edits under a
separate copy. The open project uses the merge prompt. Uploads compare the stored project with the
version the editor started from. If another device saves between the read and the write, the account
store rejects the stale upload and the studio offers the same merge choices. This requires a host
with conditional account storage enabled.

### Record details

In a record sheet or review queue, search by field name or displayed value. Pin a field to put it
first on that screen across records. The preference stores only the field key. **Copy values**
copies the displayed scalar fields, including zero and false, as plain text. Search narrows the
copy. For line tables and JSON, use the individual field controls.

In a record’s Files panel, drop files onto the panel or use **Add file**. Search by filename or
uploader. **Retry failed uploads** resends only failed files using their original upload IDs.

## Adding an ERP domain

Create `web/modules/<domain>/<id>/module.ts` with a default export using `defineModule` from
`@linearbits/sdk`. The registry discovers it by glob, so there is no central table to edit; run
`make menu` to add it to the sidebar and launcher:

```ts
import { Coins } from 'lucide-react';
import { defineEntitySurface, defineModule } from '@linearbits/sdk';

export default defineModule({
  id: 'tips', // URL segment: /erp/tips
  suite: 'people', // ERP_SUITES in @linearbits/sdk (kernel, commerce, supply, finance, people, crm-ops, analytics, automation)
  title: 'Tips',
  description: 'Tips taken at checkout, owed to each cashier until paid out.',
  icon: Coins,
  category: 'Sales', // PLATFORM_CATEGORIES in @linearbits/sdk
  scope: 'workspace',
  backendModules: ['tips'], // ERP module codes; defaults to [id]
  entities: [
    defineEntitySurface({
      id: 'entries', // /erp/tips/entries
      entity: 'TipEntry', // /api/v1/entities/TipEntry
      title: 'Tip entries',
      noun: 'Tip entry',
      resource: 'tip_entries', // permission resource: view/create/update/delete
      fields: [/* key, label, type, column, options with tones, refEntity … */],
    }),
  ],
  pages: [
    // Custom screens, lazy: { path: 'payouts', title: 'Payouts', permission: 'tip_entries:update',
    //                         load: () => import('./pages/PayoutsPage') }
  ],
});
```

Settings gathers company controls under **App configuration**. Available apps also link there from
their navigation and installed app cards. A manifest page named `settings` or `configuration`
appears automatically. Add existing setup records or shared company settings to
[`shell/applicationConfiguration.ts`](shell/applicationConfiguration.ts) when they belong in that
directory. Links resolve against the active suite, enabled apps, and route permissions.

- **Composable suite bundling.** Every manifest declares `suite: ErpSuiteId` (shared with
  `@linearbits/sdk` and mirrored in `backend/internal/suites/catalog.go`). Set
  `VITE_ERP_SUITES=commerce,supply` to build only those domain suites (always retaining `kernel`);
  `viteErpSuites.mts` strips unrequested suites before Rollup/Rolldown module resolution and splits
  output into `erp-core` plus per-suite `erp-suite-<suite>` chunks holding the suite's manifests;
  each page keeps its own lazy chunk, so a heavy page loads only when opened.

- An **entity surface** is a full screen: search, sort, paging, a detail sheet, and create, edit,
  and delete when the surface allows them and the viewer's permissions grant them. `ref` fields show
  the referenced record's name and get a search picker in forms. `baseFilter` limits a screen to one
  slice of an entity.
- **Lifecycle steps** (approve, post, launch, void) are `actions` on the surface: each names the
  statuses it applies to (`from`), runs an ERP function (`callForRecord`) or a status save
  (`saveStatus`) from `components/entityActions.ts`, and can ask for confirmation or a reason. An
  action throws `ReasonRequired` when the server wants a reason first. `statusTabs` filters the list
  by status. Options the server alone reaches (voided, awarded) are `selectable: false`: they keep
  their tone in tables but are not offered in forms.
- **What the server enforces, the form shows.** `editableIn` lists the statuses in which an existing
  record may change a field (the server protects it otherwise); `form: 'create'` fields appear only
  on new records; `deletableIn` limits Delete to some statuses; `lockedWhen` makes built-in rows
  read-only; `detail: false` keeps raw bodies out of the detail sheet. An action's `input` asks for
  one value (a person to assign, an amount) with the form's own control. `invalidates` names other
  cached reads a write must refresh (`['bootstrap']` for companies).
- **Defaults, form presets, and starter galleries.** Fields support static `defaultValue`, dynamic
  `defaultFrom` (`'today'`, `'weekStart'`, `'monthStart'`, `'yearStart'`, `'currentYear'`,
  `'companyCurrency'`, `'companyTimezone'`), `suggestions` (a `<select>` with curated choices plus
  `"Other…"` custom entry), `autoSelect` (`'default' | 'sole'`) on `ref` fields for create forms,
  and `refValueField` (e.g. `'abbreviation'` on `UnitOfMeasure` to store unit codes via
  `UnitValuePicker`). Surfaces declare `presets` (`EntityFormPreset[]`) for quick-fill template
  chips on new-record forms and `starterTemplates` (`EntityStarterTemplate[]`) for 1-click starter
  catalogs in empty tables and the toolbar's `Templates` drawer.
- Lists, status tabs, and `baseFilter` go through `POST /entities/<Entity>/filter`, which enforces
  the entity's indexed-filter allowlist. Edits send only the changed fields with `__if_updated_at`,
  so a concurrent save fails with 412 instead of being overwritten.
- The list's view state lives in the URL (`?status=&q=&sort=&page=`), and `?record=<id>` opens a
  record's detail sheet, so any filtered list or record is a link. `/` focuses search and `n` starts
  a new record. **Copy list link** shares the current search, filters, sort and layout from the
  first page. **Sort records** offers the server-supported columns in cards, boards, review and
  grouped tables. Use `,` and `.` to move between pages in a paginated list.
- Each boolean field has its own labeled switch column in ordinary and grouped tables. For a
  custom table, set `className: 'erp-switch-column'` on the column and render `TableSwitch` from
  `@erp/components/TableSwitch` with a stable accessible label. Keep row selection as checkboxes.
  Editable switches start at the end of the data columns. **Choose columns** can move, pin or
  hide them. Undo and redo follow the saved record version.
- On shared create and edit forms, select the remaining required field count to jump to the first
  empty field. **Review changes** lists edited fields and opens folded options when selected.
  **Reset all changes** restores the opening values. **Undo reset** restores the draft and its
  template until the next edit.
- A **page** is a custom screen under `web/modules/<domain>/<id>/pages/`. Build it from
  `@erp/components/*` and the SDK UI kit (`@linearbits/sdk/ui`: buttons, fields, `Card`, `Chip`,
  `EmptyState`, `Skeleton`, `Pager`, `DataTable`, `Sheet`, `useToast`, `cn`). `make web-arch`
  refuses host imports outside `@/lib`, `@/platform`, `@/design` and `@/shell`. Read data with
  `useErpResource` and call business commands with `callErpFunction`, or use `usePlatformHost()`
  from `@linearbits/sdk` (`workspace`, `viewer`, `can`, `callFunction`, `entityApi`, `state`,
  `notify`), which `shell/ErpLayout.tsx` provides. `host.context.path` and `host.context.search`
  (and `usePlatformContext()`) follow the address bar while the page is open: the host is a new
  object after each URL change, and its functions and `state` stay the same. A module never imports
  another module; shared UI goes in `components/`, shared pure helpers in `kit/`.
- **Unified drop-in discovery.** Every module in `web/modules/<domain>/<id>/module.ts` is discovered
  directly by `shell/moduleRegistry.ts`; the host's own modules in its `web/src/modules` come in
  through `lib/extensions/inTreeModules.ts`. See
  [Extending Linear Pad](https://github.com/LinearBits/linear-bits/blob/main/docs/EXTENDING.md#in-tree-platform-modules).
- **Menu data is generated.** The sidebar, app launcher and `⌘K` palette load on every Learn and
  Jobs page, so they read `shell/moduleMenu.ts`: titles, icons, page paths and permissions, without
  entity fields, actions or API clients. `make menu` writes `shell/menu/<suite>.generated.ts` from
  the `web/modules` files (a `VITE_ERP_SUITES` build keeps only its suites'); run it after adding or
  changing any of them. `make generated` (part of `make check`) and `shell/moduleMenu.test.ts` (the
  host's `test:erp`) fail on drift, and both run on every pull request (the `check-web` job in
  `.github/workflows/check.yml`). The host's production build fails if anything on the shared shell
  reaches the ERP definitions' chunks. Only `ErpWorkspaceShell.tsx` and `ErpRoutes.tsx` may import
  `shell/moduleRegistry.ts` (`scripts/check-arch.mjs`).
- **List filter and sort keys** come from `backend/docs/openapi-metadata.json`, split by owning
  suite (`entity_suites`) into `kit/fields/<suite>.generated.ts` by
  `node scripts/generators/build-erp-fields.mjs` (`--check` fails on drift). A `VITE_ERP_SUITES`
  build loads only its suites' files. Regenerate the metadata with
  `GOWORK=off go -C backend run ./cmd/openapi metadata` after a backend allowlist change.
- A module is listed only when the tenant has one of its `backendModules` enabled (bootstrap
  `plugins`); a page or surface that needs another backend module names it in its own
  `backendModules`. Pages and surfaces are gated by permission, resolved through the ERP's RBAC
  aliases (`platform/rbacAliases.ts`), so `tip_entries:update` checks the `tipentries` row's `edit`.
- Take field lists, labels, enum values, and permissions from the linear-erp domain's
  `defineEntityCrudSchema` configs. `backend/docs/entity-schemas.json` gives every entity's fields
  and types.

`shell/moduleRegistry.test.ts` checks every module against the backend: entities and fields exist in
`entity-schemas.json`, backend module codes exist, and default sorts are in the server's sort
allowlist. `platform/rbacAliases.ts` registers the aliases in `packages/erp-shared`, which mirror
`backend/internal/platform/authcore/rbac_catalog.generated.go`, and `kit/sortFields.ts` mirrors
`backend/docs/openapi-metadata.json`. Their tests fail when the two sides differ. The list endpoint
returns a default projection, so the table always sends the `fields` it shows and the detail sheet
loads the full record.

The workflow designer is built on Learn's React Flow foundation (`@xyflow/react`,
`ensureReactFlowCssLoaded`, the canvas dot grid, and edge styling), not on linear-erp's studio. In
**Runs**, select a timeline entry to jump to that step. **Needs attention** includes failures and
warnings. Copy a step link to reopen that occurrence in the same run with normal access checks.

## Extending another module's records

A module adds to another module's record pages with `recordExtensions`. The page names the record
and places the parts; it does not know which modules fill them.

```ts
recordExtensions: [
  {
    id: 'points',
    slot: 'panel', // 'panel', 'tab' or 'action'
    entity: 'Customer',
    title: 'Loyalty',
    icon: Award,
    permission: 'loyalty_accounts:view',
    load: () => import('./components/CustomerPointsPanel'),
  },
],
```

| Slot     | Where it shows                                                                       | What `load` returns                                                       |
| -------- | ------------------------------------------------------------------------------------ | ------------------------------------------------------------------------- |
| `panel`  | A section among the record's own                                                     | The section's body, without a frame                                       |
| `tab`    | The page's tab bar, as `?tab=<module>-<id>`; a folded section on a page without tabs | The tab's body                                                            |
| `action` | A button beside the record's own                                                     | A sheet, mounted when the button is pressed; it calls `onClose` when done |

- Every body gets `entity`, `recordId`, `record` and `onChanged`. Call `onChanged` after a write, so
  the page reads the record again. Types are `RecordExtensionProps` and `RecordActionProps` in
  `@linearbits/sdk`.
- A part shows only when the company has the module on and the viewer holds its `permission`. The
  code loads when it is shown, and a part that breaks fails inside its own section.
- The slots are in [`components/RecordExtensions.tsx`](components/RecordExtensions.tsx):
  `RecordPanels`, `RecordActions`, `useRecordTabs` and `RecordTab`. They are on the customer,
  supplier, product, employee, project, purchase order and sales document pages, and in every
  record's detail sheet. A new record page places them too.
- A list of records that point at this one needs no extension: **Related records** finds them from
  `ref` fields.
- To check or react to a write, extend the record
  [on the server](../../../docs/DEVELOPMENT.md#extend-another-modules-records).

## Imported apps

These former standalone apps are ERP modules served by Learn on the same origin. They have no host,
port, env URL, or deploy of their own. The original repositories are kept unchanged in
`linearbits/archived/` (see its README), which also holds master assets the modules do not ship,
such as the Big O City paintings.

| Module id                     | Route                                                                       | Former repository                                                                          |
| ----------------------------- | --------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| `price-tags`                  | `/erp/price-tags`                                                           | `linear-tools/pricetag`                                                                    |
| `resume-parser`               | `/jobs/resume-parser` in Linear Jobs (`/erp/resume-parser` redirects there) | `linear-tools/resume-parser`; now a Linear Jobs screen, listed here by its Jobs manifest   |
| `dev-tools`                   | `/erp/dev-tools`                                                            | `linear-tools/crontab`, `epoc-time`, `uuid-tool`                                           |
| `games`                       | `/games` in Learn (`/erp/games` redirects there)                            | `linear-apps/linear-games`; now Learn's arcade, listed here by its core manifest           |
| `company`                     | `/company` in Learn (`/erp/company` redirects there)                        | `linear-company`; now Learn's company site, listed here by its core manifest               |
| `big-o-city`                  | `/learn/memory/city` in Learn (`/erp/big-o-city` redirects there)           | `big-o-city`                                                                               |
| `palaces`                     | `/learn/memory/palaces` in Learn (`/erp/palaces` redirects there)           | `linear-memory-2d`                                                                         |
| `docs`                        | `/erp/docs`                                                                 | `linear-docs` (its ERP section; the platform's guides live in each repository's `docs/`)   |
| Core ERP suites & public site | `/erp`, `/erp/site` (`/erp/platform` → `/admin/erp`)                        | `linear-erp` (archived in `archived/linear-erp`; portable logic in `packages/erp-shared/`) |

Static files a module fetches at runtime (fonts, art, data, content) live in
`web/public/erp-apps/<id>/` and are requested as `/erp-apps/<id>/...`. Everything else stays in
`modules/<domain>/<id>/`. The résumé parser's NLP API is `ml/services/resume` in `linear-bits`
(`make resume-parser-dev` there).

### Unified PostgreSQL persistence & cross-module bridges

All ERP preferences, imported apps, and tools share one local-first + PostgreSQL sync store
(`createModuleStateStore` in `src/lib/persistence/moduleState.ts` and `host.state` on
`@linearbits/sdk`), backed by `public.extension_account_storage`
(`/api/extension-storage/{module}/{key}`), keeping instant local reads/writes while syncing
signed-in member state across devices (with GDPR Art. 20 export and Art. 17 erasure coverage):

- **Workspace preferences (`erp-prefs`)**: `hooks/useErpPrefs.ts` syncs density, rail collapse,
  folded categories, hidden columns, and workspace-scoped (`tenantId`) pinned and recent ERP
  screens.
- **ERP Home (`shell/ErpHome.tsx`)**: without a company workspace, renders the compact workspace
  onboarding banner (`ErpPersonalWorkspaceBanner`, which opens the slide-over `CreateWorkspaceSheet`
  on demand) plus standalone ERP tools (`docs`, `dev-tools`); inside an active company workspace,
  renders `ErpHomeBusinessPulse` (permission- and module-gated live ERP revenue, open orders,
  low-stock items, and receivables KPIs) alongside ERP pinned/recent screens and business module
  cards.
- **Recruitment Intake (`modules/people/recruitment/pages/ApplicantIntakePage.tsx`)**: files a
  stashed applicant payload (`src/lib/resume/applicantHandoff.ts`) as an ERP `JobApplication` via
  `ui/CreateApplicantSheet.tsx` or links directly to ERP Recruitment applications.
- **Linear Learn Catalog ↔ ERP Training (`modules/people/training/lib/learnCatalogBridge.ts`)**: the
  training hub (`/erp/training`, `pages/TrainingHubPage.tsx`) opens `pages/ImportLearnSheet.tsx`.
  The sheet lists Pad's `public.courses` catalog through `lib/learnCatalogBridge.ts`
  (`GET /api/content/catalog?view=index`) and imports the chosen courses with
  `POST /api/erp/training/learn-courses`. The server reads those courses from Pad's own catalog and
  creates ERP `TrainingCourse` rows (`people.training_courses`, `course_code = "LEARN:<courseId>"`)
  as the member's workspace account (`training_courses:create`). Employees launch the interactive
  course directly through `pages/LearnLink.tsx` (`learnCourseHref` in `@erp/kit/learnTraining`).
- **Memory Palaces (`erp-palaces`) & Big O City (`erp-big-o-city`)**: sync remembered 2D palace
  scenes (`palaces/progress.ts`) and visited/bookmarked 3D city rooms (`city/lib/prefs.ts`, both
  under `web/apps/memory-language/` in the `linear-memory-language` repository) to PostgreSQL, and
  deep-link each Big O City room (`RoomDetailPage.tsx`) to Coding Studio
  (`/workspace?problem=<slug>`) and Memory House (`/memory-rooms`).
- **Docs Library (`erp-docs`) ↔ Knowledge Base (`erp-knowledge`)**: sync personal doc bookmarks
  (`modules/workspace/docs/lib/knowledgeBridge.ts`) and Knowledge Base bookmarks
  (`modules/workspace/knowledge/useBookmarks.ts`) to PostgreSQL, and allow workspace authors to
  publish a doc guide directly into ERP Knowledge Base (`Document` in `crm_ops.documents`).
- **PriceTag Studio (`erp-price-tags`), Developer Tools (`erp-dev-tools`), and Reports Saved Pivots
  (`erp-reports`)**: sync label projects (`modules/sales/price-tags/store/persistence.ts`), saved
  cron/epoch/UUID items (`modules/automation/dev-tools/shared/storage.ts`), and report pivot
  configurations (`modules/overview/reports/hooks/useSavedPivots.ts`) to PostgreSQL. The pivot
  library places saved reports and templates beside the builder on wide screens and in a disclosure
  on small screens. Record relationships traces the reference fields between the reporting sources
  the current role can read. The People directory can show or hide its permitted columns.

## Design system

The ERP uses neutral surfaces with green, blue and yellow accents. `ErpApp.tsx` imports the shared
styles from `styles/erp.css`.

- **Tokens and chrome.** Category hue attributes (`data-erp-hue`, from `hueForCategory` in
  `@linearbits/sdk`) remain as semantic hooks, while chrome variables (`--eh`, `--eh-2`,
  `--eh-grad`, `--eh-soft`, `--eh-soft-2`, `--eh-line`, `--eh-ink`) use neutral surfaces and the ERP
  palette in `styles/erp-palette.css`. Green marks Customers, Finance and Automation. Blue marks
  Overview, Operations and Workspace. Yellow marks Sales and People. Keep the original app
  illustrations in full color. Semantic tones (`good`, `warn`, `bad`) stay distinct for status dots
  and alerts. Sheets portal out of the frame and set `data-erp-hue` again. Module dialogs use
  `erp-backdrop` for the same dimmed, blurred page behind them.
- **Page frame.** `ErpPage` renders a clean `bg-studio` header with a `heading-meta` eyebrow
  breadcrumb, a monochrome icon tile, the title, optional lede, actions, view options, and a pin
  button over a hairline border. `ErpPanel` takes every `ErpSection` prop and folds by default; pass
  `collapsible={false}` for one that must stay open.
- **View options.** The header's sliders button (`components/ViewOptions.tsx`) holds every layout
  toggle, kept in `useErpPrefs` and synced with the account (the copy changed most recently wins a
  cloud merge; recent screens from both devices are kept): density (compact, comfortable, spacious —
  each sets `--erp-gap`, `--erp-section-gap`, `--erp-panel-pad`, `--hpad`, and the table cell
  padding; compact and spacious also switch the app's compact or spacious type scale, while
  comfortable follows the app-wide density), page width (full or centred at `--erp-content-max`),
  page descriptions, summary tiles (`KpiRow` and `KpiStripSkeleton` hide; a one-line "Show …" button
  brings the row back and focuses it), the slim header, and focus mode (the rail steps aside; a
  "Leave focus mode" button stays on every ERP screen). It also expands or collapses every section
  on the screen (respecting sections that start folded) and resets the screen's layout. `Shift D`,
  `Shift W`, `Shift K`, and `Shift F` flip density, width, summary tiles, and focus mode; they match
  the physical key, so they work on any keyboard layout, and they never fire while typing or behind
  an open sheet. **Navigate** jumps to a section heading, copies the screen address, or opens it in
  a new tab. Screen links open the current company and omit transient query parameters. Use **Copy
  list link** to include the current filters and layout.
- **Layout kit.** `components/PageKit.tsx` is what a screen composes instead of hand-rolled flex and
  grid classes: `ErpSection` (titled, foldable, with `count`, `description`, `actions`, `padded`, an
  anchor `domId` that opens the section when the URL hash targets it, `landmark` for a screen's main
  work areas, and its own `hue`; a table placed straight in its body sits flush; header actions drop
  under the title on narrow screens; `flush` stacks frameless blocks inside an inspector with a rule
  between them (none under the inspector's header); `remember={false}` keeps a per-record group's
  fold for the visit instead of the synced prefs; `keepDescription` leaves the summary under a
  folded title; `stack` or `stack="tight"` stacks the body's children; `data-*` attributes such as
  `data-print="hide"` pass through), `focusSectionHeading(domId, { preventScroll })` (moves focus to
  a section's fold button, or its heading when it does not fold, after the focused control
  disappeared or from a contents link; `preventScroll` leaves the scroll to a smooth
  `useExpandSection` jump), `sectionIdFrom(title)` (the id a titled section folds under),
  `ErpToolbar` (`start` controls and `end` actions on one aligned row, RTL-safe; `align="end"` for
  rows of labelled fields; `sticky` floats it as a frosted bar above sticky table headers while the
  body scrolls, `sticky="bottom"` pins a form's save row, `sticky="below"` stacks a bar nested in a
  section under the page's top-sticky bar, `stickyFrom="lg"` sticks only on wide screens; a
  top-sticky bar publishes `--erp-sticky-offset` (only while it actually sticks) so the split view's
  inspector sits below it, and anchored sections land below it; a bar inside its own scroller does
  not count; `print="params"` prints a report's parameters, `print="hide"` leaves it off paper; HTML
  and `data-*` attributes pass through), `ErpGrid` (cards no narrower than `min`; `fit` stretches a
  short row, `align="start"` keeps each card its own height, lists keep `role="list"`, and HTML
  attributes such as `aria-busy` and a `ref` pass through), `ErpColumns` (side-by-side sections from
  `lg`, or `from="sm"`/`md`/`xl` (`xl` for a pair that shares the row with an inspector): `cols` or
  an uneven `template`; `as="ol"`/`ul` keeps list semantics; HTML attributes pass through),
  `ErpStack` (the density's section rhythm; `as="section"`/`article`/`ul`/`ol`/`dl`/`form` (form
  attributes and `onSubmit` pass through), HTML attributes, and a `ref`), `ViewToggle` (icon
  segments for list, grid, or board), `ErpSwitch` (an accessible on/off row: the label toggles it
  too, it centres on one line when there is no `hint`, `busy` waits for a save, `accessibleLabel`
  names it when the label carries a chip, `id` and `ref` reach the switch button so focus can return
  to it, `data-*` attributes go on the row, and it works right to left), `SplitView` (a main area
  with a hideable, sticky inspector, optional `inspectorActions`, and focus handed to the
  counterpart button on toggle; pass `open`/`onOpenChange` to drive it from a URL flag,
  `inspectorPrint="hide"` to keep a screen-only inspector off paper, and `inspectorWhat` ("the
  preview") to word its failure card "Could not show the preview." instead of "How it reads could
  not be shown."; a `flush` `ErpSection` placed straight in the inspector, even first after
  conditional siblings, draws no rule under the inspector's header, so no wrapper `<div>` is
  needed), `ErpEmpty` (`EmptyState` in a dashed panel, for a first-run or cleared view; `className`
  goes on the frame), and `useExpandSection()` (open a folded section by id, or by
  `sectionIdFrom(title)`; pass its `domId` to scroll it into view). Sheets follow the chosen density
  too (`data-erp-density` on the root; compact and spacious also give the sheet that type scale).
  The kit's layout classes are zero-specificity `:where()` rules, so a module's Tailwind utilities
  always override them. Per-screen choices — folded sections, the view mode, an open inspector — go
  through `useScreenPref` / `useViewMode` (`hooks/useScreenPref.ts`), stored under the screen's
  path, or under the route pattern on a pattern route (`rooms/:slug` remembers one layout, not one
  per room); pass `scope` to share a choice across several screens. Picking the default again
  forgets the entry, and the oldest screens are dropped once the choices near their share of the
  cloud record. `useErpPrefsSlice` subscribes to one slice of the prefs, so a fold re-renders only
  what reads it. Numbers in custom tables take `erp-num` (tabular digits, end-aligned, unwrapped)
  and `kit/format.ts` (`formatMoney`, `formatCount`, `countOf`, `formatQuantity`, `formatDecimal`,
  `formatPercent`, `formatChange`, `showingOf`, `formatList`, `formatDate`, `formatTime`,
  `formatDateTime`, `formatWeekday`, `monthLabel`, `hourLabel`, `formatAge`, `oldestRead`,
  `readTimeOf`) instead of `toFixed`; each builds its `Intl` format once per option set.
  `SearchField` takes `slashFocus` so `/` jumps to a page's main search, `size="lg"` for a hero
  search, `onClear` for a clear button, and any other input attribute (an `id`, `onKeyDown`,
  combobox ARIA, `data-*`); `printLabel` names it on paper (see Print). `LoadFailed` takes `bare`
  (no frame, inside a section body or inspector), `quiet` (a status rather than an alert, so it is
  not announced on arrival: for a panel whose page already raised the failure), `retryLabel`,
  `hint`, and a second `action`, and shows no retry without `onRetry` (another card on the page
  already retries the same read). `KpiRow` takes `essential` for figures that are the screen's
  content, and so does its loading placeholder `KpiStripSkeleton` (`components/CommerceBlocks.tsx`);
  its `id` and `ref` reach the focusable row, so a page can land focus on the figures after an
  action (the row draws the focus ring itself).
- **Building blocks.** `StatTile` (icon, tone stripe, sparkline, drill-down `to`; `value` and `hint`
  may be elements such as a `<Timestamp>`), `Sparkline` (the tile's trend line on its own), `Meter`
  (Learn's `@/design/components` bar for capacity and progress), `StatusMix` (stacked status bar +
  legend), `Segments` (options may carry a live `count` and a `tone` dot; `disabled` for read-only
  viewers), `DataTable` (density from the app's `data-density`; figure columns align to the end in
  either direction), `ErpBoard` (kanban; cards move by drag or by their own "Move to" menu, where
  the select picks a stage and the Move button commits it, so arrowing through the options never
  moves the card; when the focused card moves, focus follows it to its new column, or to the next
  card of its old column when it left the board, unless the viewer has since clicked elsewhere on
  the page; `headingLevel={2}` when it sits straight on a page; a column's own `empty`, such as a
  `NoMatches` with a Clear when a filter hid that stage's cards, replaces the board's `emptyColumn`
  text), `PeriodStepper` (`canStepBack`/`canStepForward` at the first and latest period; `shortcuts`
  adds `,` previous, `.` next, and `t` today as page keys, announced with `aria-keyshortcuts` and
  listed in the `?` sheet; turn it on for one stepper per page; it prints as "Year: 2026", where
  `printLabel` replaces the capitalised `unit`), `ButtonLink` (anchor attributes pass through),
  `ReportCsvButton` (`accessibleLabel`, `fileName`, `tooltip` for the button's own `title` such as a
  disabled reason, and other button attributes). The adjacent menu downloads TSV or JSON (aligned
  `header` and `rows` arrays) or copies the report for pasting into a spreadsheet. Use `csvOnly` for
  a fixed-format upload or template. `ErpMenu` (toolbar popover; Escape or `close()` after an action
  returns focus to its trigger; it closes when focus moves out of it, and an item that removes
  itself, such as a deleted saved view, hands focus to the item now in its place), `Sheet`, and
  `RefPicker` (a reference field whose results open as a top-layer popover pinned to the field, so a
  scrolling panel, sticky column, or sheet never clips them; it falls back to an inline dropdown
  where the Popover API is missing; `slashFocus` and `inputRef` for a page's main finder; `required`
  makes the browser refuse an empty value and drops the clear button, while `aria-required`, which a
  surrounding `Field required` passes, only tells assistive tech and keeps the clear button).
  `kit/days.ts` adds `dayMediumLabel` ("Nov 18, 2026"), `dayShortLabel` ("Nov 30", no year),
  `dayOfMonthLabel` ("1" for 2026-12-01, in the viewer's digits, for a calendar cell),
  `dayWeekdayLabel` (a week grid's column: "22 Sun" in en-US, "Sun 22" in en-GB), and
  `dayRangeLabel(from, to, { year })` (`true` names the year, "Jan 1 – 31, 2026"; `'auto'` names it
  only outside the current year). `CHIP_TONE` (`components/tones.ts`) maps an `ErpTone` to the SDK
  `Chip` tone (`<Chip tone={CHIP_TONE[option.tone ?? 'neutral']}>`). `TONE_RULE`
  (`components/ToneDot.tsx`) colours a card's status stripe on the inline-start side and is
  `!important`, so a later `border-edge` or hover border never replaces it: pair it with
  `border-s-[3px]`, never `border-l-*`. `SeeAll` takes `accessibleLabel` when several panels share
  the visible text; start it with that text ("See all urgent tickets"); `data-*` attributes
  (`data-print="hide"`) go on the link.
- **SDK primitives.** `Pager` passes `data-*` to its `<nav>` (`data-print="hide"`). `Card` takes
  `headingLevel` (an `h3` by default; `1` when the card leads a page). `Callout` passes `role` and
  `aria-*` through (`role="alert"` for a load failure). `Meter` takes `as="span"` to sit inside a
  button. `Tabs` follows the WAI-ARIA tabs pattern: one tab stop, the arrow keys (mirrored right to
  left), Home, and End move to a tab and select it; `aria-label` names the list, and `idPrefix`
  gives each tab an id and `aria-controls`, matched by spreading `tabPanelProps(idPrefix, id)`
  (`id`, `role="tabpanel"`, `aria-labelledby`) on the panel.
- **Entity lists.** Status tabs show live counts (`components/entityCounts.ts`, one-row reads cached
  under the entity's prefix, so writes refresh them). The toolbar has a density toggle that cycles
  all three densities, a column chooser (hidden columns persist per surface), and a CSV export of
  the filtered view (`kit/csv.ts`, formula-safe, capped at 2,000 rows). `?new=1` opens the create
  form.
- **Review.** Choose Review on a list (`?view=review`) to browse records beside a detail panel. Up
  and Down select a queue row. Open uses the same document route or sheet as Table. The queue stacks
  above the detail on small screens. Sales documents show read-only lines from the selected record.
  Review opens by default on the Approvals list, Approvals inbox, leave, timesheet and till
  approvals. The inbox also offers detailed and compact cards. Leave approvals retains its board,
  timesheets retain their sortable table and till requests retain their cards. Decision rights are
  the same in each layout.
- **Filters.** Every list offers its enum, flag, and reference fields that the server can filter on
  (`kit/filterFields.ts` mirrors `filter_fields` in `backend/docs/openapi-metadata.json`;
  `filterFields.test.ts` fails on drift, regenerate with `go run ./cmd/openapi metadata` in
  `backend`). Filters live in the URL as `?f.<field>=<value>`, show as removable chips, and narrow
  the tab counts too. Removing a chip moves focus to the next chip, and removing the last one (or
  Clear filters) to the Filter button; in the Filter menu, choosing a field focuses its back button
  and going back focuses that field again. Saved views (`EntityViewsMenu`) name the current query
  string.
- **Bulk, board, totals.** Surfaces with lifecycle actions or delete get a tick column (shift-click
  ticks a range from the last row ticked, while it is still shown); the bulk bar offers the actions
  every ticked row can take (no per-row input), delete, and a CSV of the ticked rows. A surface
  whose status is an enum gets a board layout (`?view=board`); cards move by drag or "Move to" only
  when the form owns the status (`boardMovesByEdit`), otherwise the board is read-only and lifecycle
  steps stay actions. Money and quantity columns add up in a page-total row (money per currency).
- **Record sheet.** Copy link, Duplicate (`duplicateSeed` blanks codes, numbers, emails), and Print
  (print CSS shows only the sheet). "Related" lists every screen whose indexed reference points at
  the record, with counts and a link to that list filtered to it (`ErpRegistryProvider` in
  `ErpApp.tsx` hands the manifests to `components/RelatedRecords`). `j`/`k` move a row cursor,
  `Enter` opens, `x` ticks and `Shift X` ticks a range (only where the table has a tick column);
  they are page keys, so Enter on a focused link or button and an open toolbar menu are left alone.
  Pure helpers: `kit/entityViews.ts`.
- **Custom record and create pages.** `recordPage` sends a row to a module page (`?id=`), and
  `createPage` sends "New", `n`, and `?new=1` to one (journals open the journal composer).
  `moduleRegistry.test.ts` checks both name a page of the same module. A page that replaces the
  record sheet can still show `<RelatedRecords entity id />`.
- **A company's own fields.** The bootstrap's `customFields` become ordinary surface fields under
  `custom_fields.<key>` (`kit/customFields.ts`), so generic lists, filters, forms, imports and
  exports show them without a change. A record page of its own places
  `<CustomFieldsSection entity record permission />`, and a form of its own uses
  `useCustomFieldDraft` with `<CustomFieldInputs>` (`components/CustomFields.tsx`).
- **Shared page helpers.** `components/printFrame.ts` prints a document or one element from a hidden
  frame (`printHtml`, `printElement`, `downloadHtml`); `components/pageKeys.ts` has
  `isTypingTarget`, `isBehindModal`, `usePageKeys`, `usePageShortcuts`, `useSlashFocus`, and
  `useListCursor` for single-key shortcuts; `useBackendModuleOn()` (`components/ErpRegistry.tsx`)
  asks whether the workspace runs a backend module before a page reads from it.
- **Error isolation.** `PanelBoundary` (`components/PanelBoundary.tsx`) keeps a render error inside
  one panel: a failure card ("Could not show `what`." / "This panel could not be shown.", "The rest
  of the page still works.", a retry) replaces it while the page keeps working. Options: `what`,
  `resetKeys` (clears itself when any value changes: a record id, a tab), `bare`, `quiet` (as on
  `LoadFailed`), `title`, `hint`, and `retryLabel` (the card's words, for another language),
  `fallbackClassName` (the failure's wrapper: a grid item's span, a gutter, centring on a canvas
  page), and `fallback(retry, error)` to draw your own. A custom fallback keeps the focus handling
  below; it sits in a `display: contents` wrapper unless `fallbackClassName` is given. It reports
  the crash (`where: 'erp-panel'`) and reloads once for a stale deploy chunk. Every boundary also
  clears when the screen changes (path, company, workspace: `ErpRoutes` publishes the route
  boundary's key through `PanelResetContext`, `components/panelReset.ts`). A crash that took the
  focused control with it moves focus to "Try again" (a custom fallback's first button); a crash
  while nothing was focused (a read landing on page load) leaves focus alone, unless the boundary
  sets `focusOnCrash`: for a surface that fills the screen (a game, a canvas), a crash on the first
  render or with focus already on the page body also moves focus to "Try again" (focus a control
  elsewhere holds is never taken). A retry puts focus back on the first control of the panel that
  replaced the card, else the enclosing section's fold button or heading, else the inspector's first
  control. `SplitView` words its inspector's card "<inspectorTitle> could not be shown.", or "Could
  not show <inspectorWhat>." Every titled `ErpSection` (and `ErpPanel`) isolates its body already
  (`isolate={false}` opts out), and `SplitView` isolates its inspector, so wrap only independent
  widgets outside those. A section or inspector bound to a selection passes the selected id, day, or
  filter as `resetKeys` (`ErpSection`) or `inspectorResetKeys` (`SplitView`), so picking another
  record retries it.
- **Freshness.** `useErpResource` returns `updatedAt` (epoch ms of the last successful read, kept
  through reloads and failures; `null` before the first), and `lastError` with `lastErrorStatus`
  (the latest failure and its HTTP status, kept while a reload is in flight and cleared by a
  success, so a quiet `LoadFailed` for a failed poll stays mounted; `error` and `errorStatus` are
  null while a read runs). `UpdatedAt` (`components/RefreshButton.tsx`; `at`, `label` = "Updated",
  `locale`, `className`) renders "Updated 3 min. ago" as a `<time>` with the full date in its
  tooltip, on one shared 30-second clock, and nothing while `at` is empty; `locale` words the time
  in a surface's own language ("قبل 3 دقائق"). `at` also takes several reads' times as an array: the
  oldest is shown, and nothing until every read has landed, so "Updated …" never claims more than
  the stalest figure. `RefreshButton` takes `updatedAt` (one time or an array, e.g.
  `updatedAt={[orders.updatedAt, stock.updatedAt]}`) and shows it before the button, and `label` /
  `updatedLabel` / `locale` for another language. Elsewhere, `oldestRead(...updatedAt)`
  (`kit/format.ts`) gives the same time: the oldest, `null` until every read has landed. `false`
  marks a read that does not apply and is skipped (`null` when none applies). `readTimeOf(read)`
  gives a read's `updatedAt`, or `false` when it was refused (401/403, also while a reload of it is
  in flight) before any success or never made (`useErpResource(null, …)`), so
  `updatedAt={[employee.updatedAt, readTimeOf(tasks)]}` (or
  `oldestRead(employee.updatedAt, readTimeOf(tasks))`) shows "Updated" even when the viewer may not
  read tasks.
- **Tests.** `useErpResource` keeps a module-level cache across the tests in a file. Call
  `resetErpResourcesForTests()` (`@erp-platform/api/useErpResource`) in `beforeEach` so a first-load
  or first-load-failure test need not run first. It is test-only: never call it from app code.
- **Dates and times.** `kit/format.ts` adds `formatDateTime` ("Nov 18, 2026, 2:05 PM"), `formatTime`
  ("2:05 PM"), and `formatDate` ("Nov 18, 2026"): the viewer's locale and zone, a `YYYY-MM-DD`
  calendar day never shifted (and with no time), `''` for anything that is not a date, including an
  impossible day such as `2026-02-30` (never rolled into March). `formatTime` and `formatDateTime`
  take `{ seconds, timeZone, hourCycle }` ("2:05:09 PM"; a company clock with
  `timeZone: 'Africa/Cairo'`; `hourCycle: 'h23'` gives "14:05" and "00:05"; a missing or unknown
  zone reads in the viewer's), and `formatDate` takes
  `{ year: false, weekday: 'short' | 'long', timeZone }` ("Nov 18"; `weekday: 'short'` with
  `year: false` gives "Tue, Dec 1", a calendar day staying on its day).
  `formatWeekday(value, 'long' | 'short' | 'narrow', { timeZone })` gives "Monday", "Mon", or "M" (a
  calendar day reads in UTC), and
  `monthLabel(value, 'short' | 'long' | 'axis' | 'axisYear' | 'name')` gives "Nov 2026", "November
  2026", "Nov", "Nov 26" (an axis spanning years), or "November" (no year) (a `YYYY-MM` or
  `YYYY-MM-DD` value reads in UTC, an instant in the viewer's zone).
  `relativeTime(value, now, locale)` (`kit/entityViews.ts`) gives "5 min. ago" or "in 2 days" within
  a week of `now` and `null` beyond it, worded in `locale` when given ("قبل 3 دقائق", "الآن";
  English keeps "just now"). `hourLabel(9)` gives "9 AM" for heatmap rows, and
  `formatAge(value, now)` gives "3 min", "5 hr", or "12 days" with no cutoff, for an "Oldest
  waiting" figure. `Timestamp` (`components/Timestamp.tsx`; `value`, `show`, `seconds`, `timeZone`,
  `locale` (the language of a `relative` time), `className`) renders a `<time dateTime>` with the
  full date and time as its tooltip, in the browser or on the server (`renderToStaticMarkup`).
  `show` is `datetime` (default) | `date` | `short` (no year, for chips) | `day` (a date field's
  calendar day: the API's `2026-11-30T00:00:00Z` stays Nov 30 in every zone, and any other instant
  is the company's day, the rule the server uses; `fieldDayOf` in `kit/days.ts`) | `time` |
  `relative` ("5 min. ago" within a week, the date and time beyond) | `age` ("12 days", kept current
  on the shared clock). Entity date and datetime cells render through it (a date field with
  `show="day"`, so its cell, CSV, and tooltip keep the written calendar day). Never show
  `toLocaleDateString()`, `toString()`, or a hard-coded `'en-US'` locale.
- **Filtered empty.** `NoMatches` (`components/HubParts.tsx`; `query`, `onClear`, `clearLabel` =
  "Clear filters", `title`, `hint`, `icon`, a second `action`, `focusAfterClear`, `bare`,
  `className`) is the "No matches" block with a way out; it announces its title through `announce()`
  when it appears and when the query changes. `title` and `hint` replace "No matches" and "Try fewer
  filters or a different search." for a filter-specific reason ("No variant is in stock") or another
  language. `noMatchesEmpty({ … })` takes the same options and returns the block, without the
  announcement, for `DataTable`'s `empty`: use it where the list already keeps a live result count,
  so the outcome is not read twice. When Clear removes the block, focus moves (only if it fell to
  the page body) to `focusAfterClear` (an element, ref, function, or CSS selector looked up nearest
  first), else the nearest search box, else the nearest section heading button, else the first
  control around the block; a clear handler that places focus itself is left alone. Keep the
  first-run empty state ("No invoices yet" with its create action) for a list that has nothing at
  all. Entity lists switch between the two.
- **Unsaved changes.** `useUnsavedChanges(dirty, { title, body, confirmLabel, cancelLabel, dir })`
  (`components/UnsavedChanges.tsx`) returns `{ guard, prompt }`: while `dirty` the browser asks
  before the tab closes or reloads, and `guard(leave)` asks "Discard changes?" before running
  `leave` (at once when clean). Render `prompt` once and route every way out through it:
  `<Sheet onClose={() => guard(close)}>`, the Cancel button too. In-app links and the back button
  are not intercepted (the app uses a plain `BrowserRouter`). Entity forms use it. `confirmLabel`
  (default "Discard changes") lets `guard()` protect a non-close action ("Submit anyway");
  `cancelLabel` and `dir` word and orient the prompt for another language.
- **Forms.** `Field` takes `required` (a decorative asterisk; never write `Name *`) and links its
  single control to the hint or error (`aria-describedby`, merged with the control's own), marking
  it `aria-invalid` while there is an error and `aria-required`, unless the control sets those
  itself. The hint and error sit beside the `<label>`, not in it, so they describe the control
  without joining its name (`.shared-field` is the wrapper). `FieldInput` and `RefPicker` pass
  `aria-describedby`, `aria-invalid`, and `aria-required` through. `Btn` takes `loading` (a spinner
  in place of the icon, `aria-busy` and `aria-disabled`): the button keeps focus but ignores clicks,
  Enter, and the form's implicit submission until it settles, so a submit cannot run twice:
  `<Btn type="submit" loading={saving}>`. Assert `aria-disabled="true"` in tests, not
  `toBeDisabled()`. `Btn` and `TextInput` take a `ref`. `size="xs"` and icon-only buttons get a 32px
  pointer target (40px on touch) from an invisible `::after`, without growing. Every optional prop
  of `Field` (`label`, `hint`, `dense`, `required`, `className`) and `Hint` (`id`, `className`), and
  `Btn`'s `loading`, also takes `undefined`. `focusFirstInvalid(root, { ariaOnly })`
  (`components/ErpFormError.tsx`) scrolls to and focuses the first `aria-invalid="true"` or natively
  invalid control after a failed submit and returns whether it found one; `ariaOnly` looks only at
  `aria-invalid="true"`, for a `noValidate` form that runs its own checks. Entity forms put a value
  error on its own field and focus it.
- **Announcements and focus.** `announce(message, politeness = 'polite', { merge })` from
  `@linearbits/sdk/ui` speaks an outcome to screen readers without showing anything (filters
  applied, rows ticked, an item moved). Its live region is created on first use and given about 150
  ms to register before the first message; later messages follow 50 ms after the region is cleared,
  so repeated ones are announced again. Only the latest message of a burst is spoken, unless a call
  passes `merge: true`: it then joins the message still waiting ("Could not load coupons. … Could
  not load redemptions. …"; a message already waiting is not repeated), for independent outcomes
  that arrive together. Use a toast for results the viewer should see, and `assertive` only to
  interrupt. After a delete, move focus to the next row or the list heading; after a create, to the
  new record or its heading. `useFocusRescue(containerRef, { rows, control, fallback })`
  (`components/focusRescue.ts`) does the first for any list: when the focused control inside the
  container leaves the page (a delete, a revoke, a card moved to another column, a lifecycle step
  whose button no longer applies) and focus fell to `<body>`, focus moves to the same row if it
  stayed (its first control), else the row now in its place, else the last row, else `fallback`,
  else the container's first control outside a table header (an empty state's action). Rows are
  `[data-row-key]` by default (as `DataTable` rows carry). Focus the viewer moved elsewhere, or a
  click on the page (even on a button that takes no focus, as in Safari), is never taken, and a
  confirm dialog in between is waited out. The container may itself sit inside a sheet or dialog:
  only a dialog outside it is waited out. The returned `arm(target?)` covers an action whose control
  sits outside the list or stays but turns disabled (a Remit button once nothing is owed): call it
  once the action succeeds; a disabled control that keeps focus (as Firefox lets it) counts as
  stranded too. `rescueFocus(target, options?)` focuses `target` only when focus was lost (`options`
  go to `focus()`, such as `{ preventScroll: true }`), and `focusLost()` says whether it was, for a
  page's own effect. Wherever the kit lands focus on something that is no control of its own (a
  `tabIndex={-1}` list, heading, or empty state, even one styled `outline-none`),
  `focusLanding(element, options?)` marks it `data-erp-landing` until it blurs, and erp.css rings it
  on `:focus-visible`, unless it draws its own `focus-visible:ring` (`KpiRow`, a board), which then
  shows alone; use it for a page's own landing too. `Sheet` and `ConfirmDialog` return focus to
  their trigger on their own. Pass `restoreFocusTo={ref}` (the list heading, the next row) when the
  action can remove or disable that trigger: focus goes there on close, or when the trigger
  disappears within ten seconds after (a row dropped once the list reloads), unless the viewer has
  clicked or moved focus meanwhile. `useFocusTrap` takes the same ref as `fallbackFocusRef`.
  `ConfirmDialog` takes `tone` (`danger`, the default, or `primary` for a step that destroys
  nothing), `cancelLabel` (so a 'Cancel draft' confirm never sits next to a second 'Cancel'),
  `busyLabel`, and `dir` for a localised dialog; while `busy` its confirm button keeps focus.
- **Keyboard.** `usePageKeys(handlers, enabled = true)` matches `event.key` (`n` and `N` differ). It
  never fires while typing, with a modifier held, or inside or behind a dialog. A dialog is any
  `[aria-modal="true"]` element or a native `<dialog>` opened with `showModal()`, even with focus
  fallen to the page body (`isBehindModal()`). It also stays off while a toolbar popup is open
  (`ErpMenu` marks its open panel `data-erp-popup`), and it leaves Enter and Space on a focused
  button or link to that control. A handler that returns `false` leaves the key unhandled (not
  prevented). To list a key in the `?` sheet under "On this page", give it as `{ run, label }`:
  `usePageKeys({ e: { run: edit, label: 'Edit details' } })`. It is listed while the page is mounted
  and the keys are enabled, and `usePageShortcuts()` returns the list. `NewButton` lists its `n`
  under its own wording and `useListCursor` its keys as "Next row", "Previous row", and "Open row".
  The shell's `?` opens the ERP sheet only once every listener has had the key, and not when one
  took it (`preventDefault`) or opened a dialog for it, so a page with its own shortcuts sheet
  claims `?` with `usePageKeys({ '?': { run, label } })` or any keydown listener that prevents it,
  with no capture-phase workaround. The shell already uses `?`, `[` (rail), `/` (search), `n` (New),
  `j`/`k`/`Enter`/`x` (rows), Esc, and Shift+D/W/K/F; `PeriodStepper` uses `,`, `.`, and `t`. The
  mobile navigation drawer takes Escape first. `useListCursor(items, keyOf, { onOpen, enabled })`
  adds `j`/`k` (both start at the first row) and `Enter` (opens) over a master list and returns
  `{ activeKey, setActiveKey, rowProps }`. `keyOf(item, index)` also gets the index, for rows that
  can lack an id. Pass `activeKey` to `DataTable`; give a custom row the `erp-cursor-row` class (the
  same start-edge bar as a table row, mirrored right to left, drawn beside the row's own focus ring)
  and spread `rowProps(key)`, which sets `data-active` and scrolls the row into view when the cursor
  reaches it. The cursor drops when its row leaves the list. `SplitView` takes `closeOnEscape`
  (default on): Escape hides the open inspector while focus is inside it or on no control (Escape
  from the main area is left alone). `NewButton` (`components/NewButton.tsx`; `noun` or `label` for
  the action's own wording ("Issue gift card"), `onClick` or `to`, `shortcut` = true, `disabled`,
  `loading` (a spinner while a create call runs; the shortcut pauses), `className`) is the page's
  one primary "New invoice" action, with the `n` shortcut and `aria-keyshortcuts`; turn `shortcut`
  off on any other create button on the same page.
- **Tables and counts.** `DataTable` already gives `aria-sort`, a sticky header inside its own
  scroller, `align: 'right'` figure columns (end-aligned in either direction), and a `footer` totals
  row; a column with `wrap: true` wraps long text instead of truncating it, `sortClearable` makes a
  third click on the sorted column call `onSort(undefined)`, and a table that overflows its scroller
  with nothing focusable inside turns the scroller into a labelled `role="region"` tab stop so the
  keyboard can scroll it. `ReportCsvButton` exports a report-like table.
  `showingOf(shown, total, one, many?)` (`kit/format.ts`) words a cut list: "Showing 20 of 1,340
  invoices", or "3 invoices" once all are shown. `formatList(items, 'and' | 'or' | 'unit', locale?)`
  joins names for a sentence in the viewer's language ("Ana, Bo, and Cy"; `'unit'`: "Ana, Bo, Cy");
  `locale` joins them in a surface's own language. A table sorted on the client uses
  `sortRowsBy(rows, sort, valueOf)` (`kit/sort.ts`): `sort` is `DataTable`'s value (`field`,
  `-field` descending), and `valueOf` is a map of readers or one `(row, field)` function. Numbers
  sort by value and text in the viewer's collation with numeric order. Empty values (`null`,
  `undefined`, `''`, `NaN`) go last in both directions, ties keep their order, and no sort or an
  unknown field returns the rows as given.
- **URL state.** `useQueryParam(name, fallback, { allowed, keepEmpty, pin })`
  (`hooks/useQueryParam.ts`) returns `[value, set]` for one piece of shareable view state (a tab, a
  segment, a selection). A `''` fallback reads as `string`, so `useQueryParam('q', '')` needs no
  type argument. Other params are kept unless the setter's `resets` names them, the fallback is not
  written unless `pin` is set (for a fallback that moves, such as today; `set(null)` still removes
  it), and an unknown or empty value reads as the fallback. With `keepEmpty`, `''` is a value of its
  own: `?from=` means "since the first posting", `set('')` writes `from=`, and `set(null)` removes
  the param (include `''` in `T`). `set(next)` replaces the history entry;
  `set(next, { push: true })` adds an entry for a step the back button should undo, and
  `set(next, { resets: ['page'] })` drops other params in the same write. The setter builds on the
  URL as it is when it runs, so a debounced call keeps params changed since. Several setters in one
  event land in one URL and add at most one history entry, so a Clear that resets several params is
  just those setters in one handler. For a search box use `useQueryText(name, { resets })`, which
  returns `[text, setText, applied]`; `resets` names params dropped in the same write when the text
  lands (or at once on clear), so a paged list returns to page one once typing rests, not on the
  first key. React Router applies URL changes in a transition, so an input bound straight to
  `useQueryParam` can lose keystrokes and its caret. `useQueryText` types into local state and
  writes the URL (replace) 300 ms after typing rests, which stays under Safari's limit on history
  writes, or at once when cleared. A URL change from elsewhere (back, a link, another setter)
  replaces the text. Clear the box through `setText('')`. Filter locally with `text`, and key a
  server read on `applied`.
- **Print.** Printing a page hides the rail, page actions, toolbars, section actions, fold chevrons,
  view toggles, pagers, the split view's inspector buttons, board "Move to" menus, `SearchField`
  boxes (icon and `/` key cap too), and anything marked `data-print="hide"`, and unclips tables, the
  page body, the inspector, and boards (their stages wrap to the page width); a printed record sheet
  still prints alone. A toolbar holding labelled fields (a report's day or register), or one marked
  `print="params"`, prints its parameters: field values without control borders, the chosen
  `Segments` option as "Label: Option", a switch's state as On or Off, and a `PeriodStepper` as
  "Year: 2026", without buttons. In a `print="params"` toolbar a `SearchField` with text prints as
  `Label: “text”` (its `printLabel`, else its `label`), also inside a `<form role="search">`; an
  empty one, and every search box outside such a toolbar, stays off paper, so a page needs no
  print-only line for its search. Mark a parameter row that should not print `print="hide"` (or
  `data-print="hide"`). `SplitView inspectorPrint="hide"` keeps a screen-only inspector off paper
  and gives the main area the full width, and an `ErpColumns` with a column marked
  `data-print="hide"` gives the remaining columns the full width.
- **Load failures.** `LoadFailed` from `@erp/components/HubParts` is the page- or panel-sized
  failure card (`title="Could not load the pipeline."`, `error={error}`, `bare` inside a section).
  `LoadFailed` from `components/CommerceBlocks.tsx` (`what`, `error`) is the compact one-line alert
  with a small retry that takes focus: keep it inside forms and sheets and in place of a KPI strip,
  and move page-level callers to the card one by one. `quiet` (also on `ErpFormError`) makes it a
  status that never takes focus: for a background refresh that failed while the last figures are
  still shown, or a read whose failure must not pull focus from a field in use. Its own live region
  is off (`aria-live="off"`), so it is spoken only through `announce()`: once, politely, without its
  retry's label, and again only when its words change; re-renders stay silent, and quiet failures
  that arrive together (two reads dropped by one network failure) are merged into one sentence, so
  none is lost. Never wrap it in another live region. The card's `quiet` stays silent, for a panel
  or spot whose page already raised the failure.
- **Module hubs.** On a module's landing page, `ErpPage` reuses the workspace illustration.
  Figure cards, quick actions and shortcuts adapt to the width available inside the dashboard.
  Detail screens and full-height canvases keep their own layout and icon.
  A module without a landing page gets `shell/ModuleHub.tsx`: its tools, a live
  tile per surface (count + status mix + quick "New"), and its latest records.
- **Navigation.** The unified persistent `PlatformSidebar` (`ErpSidebarHost`) shows hued module
  chips, pinned screens, foldable categories, and collapses to an icon strip (`[`). `⌘K` opens the
  unified Command & Search Palette (`GlobalSearchDialog`) across Learn, Jobs, Admin, and every ERP
  module/screen (including recent screens, "New <record>" actions, and "My roles & permissions").
  Two-key `g` + letter chords (`kit/navChords.ts`, `shell/useNavChords.ts`, `shell/ErpChordHud.tsx`)
  work in every rail: each Learn row in `shell/learnRail.ts` and Jobs row in
  `shell/TechPrepRail.tsx` declares its own `chord` letter, unique within that rail (the Jobs rail
  lists its six areas, Home, Pipeline, Find jobs, Apply Kit, Hiring and Settings; the pages of an
  area are tabs under the Jobs header), and `shell/useErpNavChords.ts` limits the ERP set to modules
  the viewer can open. Rail tooltips show the keys, at once on the icon strip and after a second on
  the expanded rail. In ERP they jump straight to enabled ERP workspaces (`g h` Home, `g a` Apps,
  `g s` Sales, `g c` Customers, `g f` Finance, `g i` Inventory, `g p` People, `g o` Operations,
  `g w` Workflows, `g r` Reports, `g k` Collaboration, `g t` Settings) while showing a floating
  chord HUD. `?` lists every shortcut, including the `g` chords and the page's own labelled keys.
  Density, the collapsed rail, folded categories, pins, recents, and hidden columns live in
  `hooks/useErpPrefs.ts` (backed by `createModuleStateStore`).
- **Role inspector, resilience & undo.** `RoleAccessSheet` (`components/RoleAccessSheet.tsx`,
  `kit/roleAccess.ts`, opened from View Options or `⌘K`) shows the viewer's roles in the company,
  allowed vs. restricted actions grouped by area, and live search. `ErpResilienceBanners`
  (`shell/ErpResilienceBanners.tsx`, `hooks/useErpResilience.ts`, `@erp-platform/api/clockSkew.ts`)
  monitors offline connectivity with retry, live WebSocket reconnection, and passive HTTP `Date`
  clock-skew detection (>5 min drift). `ErpUndoProvider` (`hooks/useErpUndo.tsx`) provides a
  workspace-wide reversible-action toast stack (`Cmd/Ctrl+Z`, 6-second Undo/Redo bar) wired into
  record edits, Kanban moves, and task board moves.
- **Record sheets, forms & table views.** Every entity detail sheet
  (`components/EntityDetailBody.tsx`) leads with `ArchivedRibbon` (for
  archived/voided/cancelled/inactive records), an interactive Odoo-style `StatusPipeline`
  (`components/StatusPipeline.tsx`), inline `RecordLogicDecisionHints`
  (`components/RecordLogicDecisionHints.tsx`), top-of-sheet `EntitySmartButtons`
  (`components/SmartButtonsBar.tsx`), and prev/next `EditPaginationBar` (`Alt+←`/`Alt+→`). Entity
  forms support `Cmd/Ctrl+S` and `Cmd/Ctrl+Enter` saving with a dirty-field count in the footer,
  `RefPicker` offers inline `+ New <entity>` creation (`components/InlineCreateSheet.tsx`) without
  leaving the parent form, and settings/composer screens pair with a floating `PendingChangesBar`
  (`components/PendingChangesBar.tsx`). Entity lists support `?group=<field>` collapsible grouping
  with per-group currency/quantity subtotals (`components/GroupedEntityTable.tsx`), responsive
  stacked cards (`?view=cards`, automatic on `< 640px` via `components/MobileEntityCardList.tsx`),
  right-click `RowContextMenu` (`components/RowContextMenu.tsx`), and reduced-motion-safe visual
  enrichment classes in `styles/erp.css`.
- **Rules and workflows on every record.** A page that opens one record renders
  `<RecordAutomationBar entity recordId recordLabel record />` under its header; a board, a list or
  an entry form renders it without a record in the header's actions
  (`components/RecordAutomationBar.tsx`; `shell/recordPages.test.ts` fails for a `recordPage`
  without it). Entity tables and their sheets, row menus and `QuickActionSheet` have it built in. An
  app's settings render `<ModuleAutomationPanel moduleId />`
  (`components/ModuleAutomationPanel.tsx`). Both draw nothing and read nothing for people without
  `workflowlogic:view` or `workflows:view` (`components/automationAccess.ts`), and read nothing
  before they are opened. An error that names a rule (`@erp-platform/api/ruleRefusal.ts`) gets a
  link to it in toasts (`components/RuleRefusals.tsx`), in `ErpFormError` and in the undo bar:
  screens show the error's message and do nothing else for it.
- **Domain workflows.** Sales order/quotation composition includes one-click commercial clause chips
  (`modules/sales/sales/components/DocumentTextTemplates.tsx`); Catalog supports side-by-side
  variant comparison (`modules/operations/catalog/components/VariantCompareSheet.tsx`) and printable
  product spec cards (`PrintProductCardSheet.tsx`); HR profiles render printable employee ID badges
  (`modules/people/hr/components/profile/PrintableEmployeeCardSheet.tsx`); Access role edits preview
  and confirm structured before/after diffs (`components/ReviewSubmitDialog.tsx`); Collaboration
  tasks include tabbed `SubtaskManager` and `TimeTracker` panels inside the task workspace sheet;
  and Pivot Builder cells open in-place `PivotDrilldownSheet` record inspection with CSV export.
- **Supabase-Studio micro-enhancements.** Data grids add hover-cell `Cmd/Ctrl+C` copying
  (`hooks/useCellCopyShortcut.ts`), stale-while-revalidating `LoadingOpacity` dimming
  (`components/LoadingOpacity.tsx`), bottom `GridFooter` status strips
  (`components/GridFooter.tsx`), split CSV/JSON/TSV export (`components/DownloadResultsButton.tsx`),
  search `/` shortcut keycaps, `OperatorSymbolBadge` filter glyphs
  (`components/OperatorSymbolBadge.tsx`), horizontal `ScrollFade` overflow edge fades
  (`components/ScrollFade.tsx`), and searchable/reorderable/pinnable `ColumnMenu`
  (`components/ColumnMenu.tsx` backed by `columnOrder` / `pinnedColumns` in `useErpPrefs.ts`).
  Detail drawers and inspectors add hover-copyable `DetailRow`, `BooleanDot`, and `CopyableIdPill`
  (`components/DetailRow.tsx`, `components/CopyButton.tsx`), collapsible syntax-highlighted
  `JsonFormatter` (`components/JsonFormatter.tsx`, also wired into `EntityRevisions` and webhook
  deliveries), on-demand `ReferenceRecordPeek` foreign-key preview popovers
  (`components/ReferenceRecordPeek.tsx`), and `TimestampInfo` Local/Relative/UTC hover tooltips
  (`components/TimestampInfo.tsx`). Observability and security views add `StatusCode` HTTP badges
  and `LogsBarChart` delivery histograms (`components/StatusCode.tsx`,
  `components/LogsBarChart.tsx`), `PasswordStrengthBar` requirement meters
  (`components/PasswordStrengthBar.tsx`), live pulsing `StatusDot` indicators
  (`components/StatusDot.tsx`), tenant-scoped recent `⌘K` command history
  (`hooks/useCommandMenuHistory.ts`), and drag/keyboard-resizable desktop sidebar width (`railWidth`
  in `shell/ErpSidebarHost.tsx`).
- **Studio components (`components/studio/`).** Five adapted Apache-2.0 Supabase Studio parts:
  `TimelineChart` and `ChartHighlightActions` (`charts/`), `CollapsibleDetailSection` (`data/`),
  `TwoOptionToggle` (`forms/`) and `ErrorCodeTooltip` (`feedback/`). `PlatformLogsTab`,
  `AuditLogPage`, `EntityRevisions`, `LogicRevisionDiffSheet` and `DeliveryDetail` use them. Import
  every other shared part, such as `LiveButton`, `NoPermission` or `AuditDiffViewer`, from
  `@linearbits/sdk/ui`. Add a part here only when an ERP page uses it and no other app would.

## License

The [ERP application](../../../LICENSE-MAP.md#application-code) uses [BUSL-1.1](../../../LICENSE)
with [Canvas exclusions](../../../LICENSE-CANVAS.md). The
[shared contracts](../../../packages/erp-shared/LICENSE), add-ons and ERP ML service retain
AGPL-3.0-or-later. Keep the applicable [notices](../../../NOTICE) and previous grants.

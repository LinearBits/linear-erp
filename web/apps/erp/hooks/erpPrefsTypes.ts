import {
  DEFAULT_SIDEBAR_BEHAVIOR,
  isSidebarBehavior,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';

/** Scope key for workspace-keyed preferences (`tenantId` or `'personal'` in Personal Mode). */
export const ERP_PERSONAL_SCOPE = 'personal';

export function erpPrefsScopeKey(tenantId: string | null | undefined): string {
  const trimmed = typeof tenantId === 'string' ? tenantId.trim() : '';
  return trimmed || ERP_PERSONAL_SCOPE;
}

/** A screen the viewer can return to: pinned in the rail or listed as recent. */
export interface ErpScreenRef {
  /** In-app path under `/erp` (no query). */
  readonly path: string;
  readonly label: string;
  readonly moduleId: string;
}

export const ERP_DENSITIES = ['compact', 'comfortable', 'spacious'] as const;
export type ErpDensity = (typeof ERP_DENSITIES)[number];
export const ERP_DENSITY_LABEL: Readonly<Record<ErpDensity, string>> = {
  compact: 'Compact',
  comfortable: 'Comfortable',
  spacious: 'Spacious',
};

/** `contained` centres the page body at a readable width; `full` uses the whole pane. */
export type ErpContentWidth = 'full' | 'contained';

function isErpContentWidth(value: unknown): value is ErpContentWidth {
  return value === 'full' || value === 'contained';
}

/** A per-screen layout choice: a folded section, a view mode, an open inspector. */
export type ScreenPrefValue = string | number | boolean;
export type ScreenPrefs = Readonly<Record<string, ScreenPrefValue>>;

export interface ErpPrefs {
  readonly density: ErpDensity;
  readonly contentWidth: ErpContentWidth;
  /** Page header descriptions under each title. */
  readonly showLedes: boolean;
  /** KPI summary tiles on hubs and reports. */
  readonly showKpis: boolean;
  /** The page header slims down (lede folds away) once the body scrolls. */
  readonly condenseHeader: boolean;
  /** Hides the navigation rail and breadcrumbs on ERP screens. */
  readonly focusMode: boolean;
  /** Desktop sidebar mode: 'expandable' (hover overlay), 'open' (pinned), or 'closed' (icon rail). */
  readonly sidebarBehavior: SidebarBehavior;
  /** Legacy mirror of `sidebarBehavior === 'closed'`. */
  readonly railCollapsed: boolean;
  /** Inside an app, the rail lists only that app's category; the rest wait under "Other apps". */
  readonly railFocus: boolean;
  /** Rail categories folded shut. */
  readonly foldedCategories: readonly string[];
  /** Per workspace (tenant id). */
  readonly pinned: Readonly<Record<string, readonly ErpScreenRef[]>>;
  readonly recents: Readonly<Record<string, readonly ErpScreenRef[]>>;
  /** App ids the viewer pinned to the top of the app launcher, in pin order. */
  readonly pinnedApps: readonly string[];
  /** App ids the viewer opened lately, newest first. */
  readonly recentApps: readonly string[];
  /** Per entity surface (`<module>/<surface>`): column keys the viewer hid. */
  readonly hiddenColumns: Readonly<Record<string, readonly string[]>>;
  /** Per entity surface: custom column display order. */
  readonly columnOrder: Readonly<Record<string, readonly string[]>>;
  /** Per entity surface: column key pinned to the leading edge. */
  readonly pinnedColumns: Readonly<Record<string, string>>;
  /** Custom desktop ERP sidebar width in px (180–360); undefined uses default CSS width. */
  readonly railWidth?: number | undefined;
  /** Per screen path: that screen's layout choices. */
  readonly screenPrefs: Readonly<Record<string, ScreenPrefs>>;
  /** When this device last changed anything (ms): the newer copy wins a cloud merge. */
  readonly updatedAt: number;
}

const MAX_RECENTS = 8;
const MAX_PINNED = 12;
const MAX_PINNED_APPS = 16;
const MAX_RECENT_APPS = 8;
const MAX_SCREEN_PREF_SCREENS = 200;
/** Screen choices share a ~30 KiB cloud record with pins and recents; keep them well under it. */
const SCREEN_PREFS_BUDGET = 12_000;

export const DEFAULT_ERP_PREFS: ErpPrefs = {
  density: 'comfortable',
  contentWidth: 'contained',
  showLedes: true,
  showKpis: true,
  condenseHeader: true,
  focusMode: false,
  sidebarBehavior: DEFAULT_SIDEBAR_BEHAVIOR,
  railCollapsed: false,
  railFocus: true,
  foldedCategories: [],
  pinned: {},
  recents: {},
  pinnedApps: [],
  recentApps: [],
  hiddenColumns: {},
  columnOrder: {},
  pinnedColumns: {},
  screenPrefs: {},
  updatedAt: 0,
};

function isScreenList(value: unknown): value is ErpScreenRef[] {
  return (
    Array.isArray(value) &&
    value.every(
      (item) =>
        typeof item === 'object' &&
        item !== null &&
        typeof (item as ErpScreenRef).path === 'string' &&
        typeof (item as ErpScreenRef).label === 'string' &&
        typeof (item as ErpScreenRef).moduleId === 'string',
    )
  );
}

function screenMap(value: unknown): Record<string, readonly ErpScreenRef[]> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, readonly ErpScreenRef[]> = {};
  for (const [key, list] of Object.entries(value)) if (isScreenList(list)) out[key] = list;
  return out;
}

function stringList(value: unknown, max: number): readonly string[] {
  if (!Array.isArray(value)) return [];
  return [...new Set(value.filter((v): v is string => typeof v === 'string' && v !== ''))].slice(
    0,
    max,
  );
}

function stringListMap(value: unknown): Record<string, readonly string[]> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, readonly string[]> = {};
  for (const [key, list] of Object.entries(value)) {
    if (Array.isArray(list) && list.every((v) => typeof v === 'string')) out[key] = list;
  }
  return out;
}

function stringMap(value: unknown): Record<string, string> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, string> = {};
  for (const [key, v] of Object.entries(value)) {
    if (typeof v === 'string' && v !== '') out[key] = v;
  }
  return out;
}

function clampRailWidth(value: unknown): number | undefined {
  if (typeof value !== 'number' || !Number.isFinite(value)) return undefined;
  return Math.round(Math.min(340, Math.max(180, value)));
}

function isScreenPrefValue(value: unknown): value is ScreenPrefValue {
  return (
    typeof value === 'string' ||
    typeof value === 'boolean' ||
    (typeof value === 'number' && Number.isFinite(value))
  );
}

function screenPrefsMap(value: unknown): Record<string, ScreenPrefs> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, ScreenPrefs> = {};
  for (const [screen, prefs] of Object.entries(value).slice(-MAX_SCREEN_PREF_SCREENS)) {
    if (typeof prefs !== 'object' || prefs === null) continue;
    const kept: Record<string, ScreenPrefValue> = {};
    for (const [key, v] of Object.entries(prefs)) if (isScreenPrefValue(v)) kept[key] = v;
    if (Object.keys(kept).length) out[screen] = kept;
  }
  return out;
}

function isErpDensity(value: unknown): value is ErpDensity {
  return typeof value === 'string' && (ERP_DENSITIES as readonly string[]).includes(value);
}

/** Reads stored prefs, dropping anything malformed rather than trusting it. */
export function parseErpPrefs(raw: string | null): ErpPrefs {
  if (!raw) return DEFAULT_ERP_PREFS;
  try {
    const value = JSON.parse(raw) as Record<string, unknown>;
    const sidebarBehavior: SidebarBehavior = isSidebarBehavior(value['sidebarBehavior'])
      ? value['sidebarBehavior']
      : value['railCollapsed'] === true
        ? 'closed'
        : DEFAULT_SIDEBAR_BEHAVIOR;
    return {
      density: isErpDensity(value['density']) ? value['density'] : DEFAULT_ERP_PREFS.density,
      contentWidth: isErpContentWidth(value['contentWidth'])
        ? value['contentWidth']
        : DEFAULT_ERP_PREFS.contentWidth,
      showLedes: value['showLedes'] !== false,
      showKpis: value['showKpis'] !== false,
      condenseHeader: value['condenseHeader'] !== false,
      focusMode: value['focusMode'] === true,
      sidebarBehavior,
      railCollapsed: sidebarBehavior === 'closed',
      railFocus: value['railFocus'] !== false,
      foldedCategories: Array.isArray(value['foldedCategories'])
        ? value['foldedCategories'].filter((v): v is string => typeof v === 'string')
        : [],
      pinned: screenMap(value['pinned']),
      recents: screenMap(value['recents']),
      pinnedApps: stringList(value['pinnedApps'], MAX_PINNED_APPS),
      recentApps: stringList(value['recentApps'], MAX_RECENT_APPS),
      hiddenColumns: stringListMap(value['hiddenColumns']),
      columnOrder: stringListMap(value['columnOrder']),
      pinnedColumns: stringMap(value['pinnedColumns']),
      ...(clampRailWidth(value['railWidth']) !== undefined
        ? { railWidth: clampRailWidth(value['railWidth']) }
        : {}),
      screenPrefs: screenPrefsMap(value['screenPrefs']),
      updatedAt:
        typeof value['updatedAt'] === 'number' && Number.isFinite(value['updatedAt'])
          ? value['updatedAt']
          : 0,
    };
  } catch {
    return DEFAULT_ERP_PREFS;
  }
}

function mergeRecentLists(
  newer: Readonly<Record<string, readonly ErpScreenRef[]>>,
  older: Readonly<Record<string, readonly ErpScreenRef[]>>,
): Record<string, readonly ErpScreenRef[]> {
  const out: Record<string, readonly ErpScreenRef[]> = {};
  for (const tenant of new Set([...Object.keys(newer), ...Object.keys(older)])) {
    const seen = new Set<string>();
    out[tenant] = [...(newer[tenant] ?? []), ...(older[tenant] ?? [])]
      .filter((item) => !seen.has(item.path) && Boolean(seen.add(item.path)))
      .slice(0, MAX_RECENTS);
  }
  return out;
}

/**
 * Local and cloud copies meet: the copy changed more recently wins whole, so a
 * choice made on another device arrives and a deletion stays deleted. Recent
 * screens and apps are the exception: both devices' visits are kept, newest first.
 */
export function mergeErpPrefs(local: ErpPrefs, remote: ErpPrefs): ErpPrefs {
  const [newer, older] = remote.updatedAt > local.updatedAt ? [remote, local] : [local, remote];
  return {
    ...newer,
    recents: mergeRecentLists(newer.recents, older.recents),
    recentApps: [...new Set([...newer.recentApps, ...older.recentApps])].slice(0, MAX_RECENT_APPS),
  };
}

/** Moves `screen` to the front of a workspace's recents. */
export function withRecent(prefs: ErpPrefs, tenantId: string, screen: ErpScreenRef): ErpPrefs {
  const list = prefs.recents[tenantId] ?? [];
  if (list[0]?.path === screen.path && list[0].label === screen.label) return prefs;
  const next = [screen, ...list.filter((item) => item.path !== screen.path)].slice(0, MAX_RECENTS);
  return { ...prefs, recents: { ...prefs.recents, [tenantId]: next } };
}

/** Pins `screen`, or unpins it when it is already pinned. */
export function withPinToggled(prefs: ErpPrefs, tenantId: string, screen: ErpScreenRef): ErpPrefs {
  const list = prefs.pinned[tenantId] ?? [];
  const next = list.some((item) => item.path === screen.path)
    ? list.filter((item) => item.path !== screen.path)
    : [...list, screen].slice(-MAX_PINNED);
  return { ...prefs, pinned: { ...prefs.pinned, [tenantId]: next } };
}

/** Pins the app to the top of the launcher, or unpins it when it is already there. */
export function withAppPinToggled(prefs: ErpPrefs, appId: string): ErpPrefs {
  const pinnedApps = prefs.pinnedApps.includes(appId)
    ? prefs.pinnedApps.filter((id) => id !== appId)
    : [...prefs.pinnedApps, appId].slice(-MAX_PINNED_APPS);
  return { ...prefs, pinnedApps };
}

/** Moves the app to the front of the recently opened apps. */
export function withRecentApp(prefs: ErpPrefs, appId: string): ErpPrefs {
  if (prefs.recentApps[0] === appId) return prefs;
  const recentApps = [appId, ...prefs.recentApps.filter((id) => id !== appId)].slice(
    0,
    MAX_RECENT_APPS,
  );
  return { ...prefs, recentApps };
}

export function withHiddenColumns(
  prefs: ErpPrefs,
  surfaceKey: string,
  hidden: readonly string[],
): ErpPrefs {
  const hiddenColumns = { ...prefs.hiddenColumns };
  if (hidden.length) hiddenColumns[surfaceKey] = hidden;
  else delete hiddenColumns[surfaceKey];
  return { ...prefs, hiddenColumns };
}

export function withColumnOrder(
  prefs: ErpPrefs,
  surfaceKey: string,
  order: readonly string[],
): ErpPrefs {
  const columnOrder = { ...prefs.columnOrder };
  if (order.length) columnOrder[surfaceKey] = order;
  else delete columnOrder[surfaceKey];
  return { ...prefs, columnOrder };
}

export function withPinnedColumn(
  prefs: ErpPrefs,
  surfaceKey: string,
  columnKey: string | undefined,
): ErpPrefs {
  const pinnedColumns = { ...prefs.pinnedColumns };
  if (columnKey) pinnedColumns[surfaceKey] = columnKey;
  else delete pinnedColumns[surfaceKey];
  return { ...prefs, pinnedColumns };
}

export function withColumnsReset(prefs: ErpPrefs, surfaceKey: string): ErpPrefs {
  const hiddenColumns = { ...prefs.hiddenColumns };
  const columnOrder = { ...prefs.columnOrder };
  const pinnedColumns = { ...prefs.pinnedColumns };
  delete hiddenColumns[surfaceKey];
  delete columnOrder[surfaceKey];
  delete pinnedColumns[surfaceKey];
  return { ...prefs, hiddenColumns, columnOrder, pinnedColumns };
}

export function withSidebarBehavior(prefs: ErpPrefs, behavior: SidebarBehavior): ErpPrefs {
  if (prefs.sidebarBehavior === behavior && prefs.railCollapsed === (behavior === 'closed')) {
    return prefs;
  }
  return { ...prefs, sidebarBehavior: behavior, railCollapsed: behavior === 'closed' };
}

export function withRailWidth(prefs: ErpPrefs, width: number | undefined): ErpPrefs {
  const clamped = width === undefined ? undefined : clampRailWidth(width);
  if (prefs.railWidth === clamped) return prefs;
  if (clamped === undefined) {
    const { railWidth: _removed, ...rest } = prefs;
    return rest;
  }
  return { ...prefs, railWidth: clamped };
}

export function withFoldToggled(prefs: ErpPrefs, category: string): ErpPrefs {
  const folded = prefs.foldedCategories.includes(category)
    ? prefs.foldedCategories.filter((c) => c !== category)
    : [...prefs.foldedCategories, category];
  return { ...prefs, foldedCategories: folded };
}

/** The next density in the compact → comfortable → spacious cycle. */
export function nextDensity(density: ErpDensity): ErpDensity {
  return ERP_DENSITIES[(ERP_DENSITIES.indexOf(density) + 1) % ERP_DENSITIES.length] ?? 'compact';
}

/** Sets one layout choice for a screen; `undefined` forgets it (back to the default). */
export function withScreenPref(
  prefs: ErpPrefs,
  screenKey: string,
  key: string,
  value: ScreenPrefValue | undefined,
): ErpPrefs {
  const screen = prefs.screenPrefs[screenKey] ?? {};
  if (screen[key] === value) return prefs;
  const nextScreen: Record<string, ScreenPrefValue> = { ...screen };
  if (value === undefined) delete nextScreen[key];
  else nextScreen[key] = value;
  const { [screenKey]: _previous, ...others } = prefs.screenPrefs;
  const screenPrefs: Record<string, ScreenPrefs> = others;
  if (Object.keys(nextScreen).length) screenPrefs[screenKey] = nextScreen;
  const keys = Object.keys(screenPrefs);
  for (const stale of keys.slice(0, Math.max(0, keys.length - MAX_SCREEN_PREF_SCREENS))) {
    delete screenPrefs[stale];
  }
  for (const oldest of Object.keys(screenPrefs)) {
    if (JSON.stringify(screenPrefs).length <= SCREEN_PREFS_BUDGET) break;
    if (oldest !== screenKey) delete screenPrefs[oldest];
  }
  return { ...prefs, screenPrefs };
}

/** Sets several of a screen's choices at once (expand or collapse every section). */
export function withScreenPrefsPatch(
  prefs: ErpPrefs,
  screenKey: string,
  patch: Readonly<Record<string, ScreenPrefValue | undefined>>,
): ErpPrefs {
  let next = prefs;
  for (const [key, value] of Object.entries(patch))
    next = withScreenPref(next, screenKey, key, value);
  return next;
}

/** Forgets every layout choice made on one screen. */
export function withScreenPrefsReset(prefs: ErpPrefs, screenKey: string): ErpPrefs {
  if (!(screenKey in prefs.screenPrefs)) return prefs;
  const { [screenKey]: _dropped, ...screenPrefs } = prefs.screenPrefs;
  return { ...prefs, screenPrefs };
}

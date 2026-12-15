/**
 * Saved pivots (linear-erp FavoritesMenu / `useSavedPivotViews`): a named
 * pivot setup — record type, rows, columns, measure, period, table or chart —
 * kept in this browser per workspace and company, since the entity and its
 * figures are company data. The pivot itself is re-run on open.
 */

const PIVOT_VIEWS = ['table', 'chart'] as const;
export type PivotView = (typeof PIVOT_VIEWS)[number];

/** The URL parameters a pivot is made of; '' means the page default. */
export interface PivotSetup {
  readonly entity: string;
  readonly rows: string;
  readonly cols: string;
  readonly measure: string;
  readonly period: string;
  readonly view: PivotView;
}

export interface SavedPivot extends PivotSetup {
  readonly id: string;
  readonly name: string;
  /** ISO time of the last save. */
  readonly savedAt: string;
}

export const SAVED_PIVOTS_PREFIX = 'erp.reports.pivots.v1';
export const MAX_SAVED_PIVOTS = 30;
export const MAX_PIVOT_NAME = 80;

const SETUP_KEYS = ['entity', 'rows', 'cols', 'measure', 'period'] as const;

export function savedPivotsKey(
  tenantId: string,
  companyId: string,
  accountId?: string | null,
): string {
  const base = `${SAVED_PIVOTS_PREFIX}:${tenantId || '-'}:${companyId || '-'}`;
  return accountId ? `${base}:account:${accountId}` : base;
}

const text = (value: unknown, max = 120): string =>
  typeof value === 'string' ? value.trim().slice(0, max) : '';

export function isPivotView(value: unknown): value is PivotView {
  return PIVOT_VIEWS.includes(value as PivotView);
}

/** Stored pivots, trusted only as far as they are well formed; newest first. */
export function parseSavedPivots(raw: string | null): SavedPivot[] {
  if (!raw) return [];
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  const out: SavedPivot[] = [];
  for (const item of value as Record<string, unknown>[]) {
    if (!item || typeof item !== 'object') continue;
    const id = text(item['id'], 64);
    const name = text(item['name'], MAX_PIVOT_NAME);
    const entity = text(item['entity'], 64);
    if (!id || !name || !entity || seen.has(id)) continue;
    seen.add(id);
    out.push({
      id,
      name,
      entity,
      rows: text(item['rows']),
      cols: text(item['cols']),
      measure: text(item['measure']),
      period: text(item['period'], 16),
      view: isPivotView(item['view']) ? item['view'] : 'table',
      savedAt: text(item['savedAt'], 40),
    });
  }
  return out.sort((a, b) => b.savedAt.localeCompare(a.savedAt)).slice(0, MAX_SAVED_PIVOTS);
}

export function serializeSavedPivots(list: readonly SavedPivot[]): string {
  return JSON.stringify(list);
}

/** The setup the page's URL describes. */
export function setupFromParams(params: URLSearchParams): PivotSetup {
  const view = params.get('view');
  return {
    entity: params.get('entity') ?? '',
    rows: params.get('rows') ?? '',
    cols: params.get('cols') ?? '',
    measure: params.get('measure') ?? '',
    period: params.get('period') ?? '',
    view: isPivotView(view) ? view : 'table',
  };
}

/** The query string that reopens a saved pivot (defaults left out). */
export function pivotSearch(setup: PivotSetup): string {
  const params = new URLSearchParams();
  for (const key of SETUP_KEYS) if (setup[key]) params.set(key, setup[key]);
  if (setup.view !== 'table') params.set('view', setup.view);
  return params.toString();
}

/** Same pivot: every setup field equal, an empty one standing for the default. */
export function sameSetup(a: PivotSetup, b: PivotSetup): boolean {
  return SETUP_KEYS.every((key) => a[key] === b[key]) && a.view === b.view;
}

/**
 * Saves `setup` as `name`. A pivot with the same name (any case) is replaced
 * in place of a duplicate; the list keeps the newest {@link MAX_SAVED_PIVOTS}.
 */
export function savePivot(
  list: readonly SavedPivot[],
  name: string,
  setup: PivotSetup,
  now: Date,
  makeId: () => string,
): SavedPivot[] {
  const clean = name.trim().slice(0, MAX_PIVOT_NAME);
  if (!clean || !setup.entity) return [...list];
  const existing = list.find((p) => p.name.toLowerCase() === clean.toLowerCase());
  const saved: SavedPivot = {
    ...setup,
    id: existing?.id ?? makeId(),
    name: clean,
    savedAt: now.toISOString(),
  };
  return [saved, ...list.filter((p) => p.id !== saved.id)].slice(0, MAX_SAVED_PIVOTS);
}

export function removePivot(list: readonly SavedPivot[], id: string): SavedPivot[] {
  return list.filter((p) => p.id !== id);
}

/** A name for a new pivot from what it shows ("Sales by Status and Month"). */
export function suggestPivotName(entityLabel: string, rowLabel: string, colLabel: string | null) {
  return `${entityLabel} by ${rowLabel}${colLabel ? ` and ${colLabel}` : ''}`.slice(
    0,
    MAX_PIVOT_NAME,
  );
}

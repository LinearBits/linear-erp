/**
 * The template catalog (linear-erp `domains/templates-studio`), rebuilt on
 * what the server holds: the company's document templates (`Template`), the
 * built-in standard layout (`GET /templates/standard`), its partials
 * (`GET /templates/partials`), and previews rendered against sample data
 * (`POST /templates/preview`). Industry packs (`GET /plugins/packs`) turn on
 * the apps a kind of business needs and create its starter receipt templates,
 * business rules and workflows (`POST /plugins/packs/{id}/apply`).
 */

export const DOCUMENT_KINDS = [
  { value: 'invoice', label: 'Invoice', plural: 'Invoices' },
  { value: 'quotation', label: 'Quotation', plural: 'Quotations' },
  { value: 'sales_order', label: 'Sales order', plural: 'Sales orders' },
  { value: 'purchase_order', label: 'Purchase order', plural: 'Purchase orders' },
] as const;

export type DocumentKind = (typeof DOCUMENT_KINDS)[number]['value'];

export function isDocumentKind(value: unknown): value is DocumentKind {
  return DOCUMENT_KINDS.some((k) => k.value === value);
}

/** A document kind's label, or the stored value when the catalog does not know it. */
export function kindLabel(value: string): string {
  return DOCUMENT_KINDS.find((k) => k.value === value)?.label ?? value;
}

export interface TemplateRow {
  readonly id: string;
  readonly name: string;
  readonly category: string;
  readonly isDefault: boolean;
  readonly isActive: boolean;
  readonly updatedAt: string;
  readonly description: string;
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

export function readTemplateRows(
  items: readonly Readonly<Record<string, unknown>>[],
): TemplateRow[] {
  return items
    .map((r) => ({
      id: text(r['id']),
      name: text(r['name']) || 'Untitled template',
      category: text(r['category']),
      isDefault: r['is_default'] === true,
      isActive: r['is_active'] !== false,
      updatedAt: text(r['updated_at']),
      description: text(r['description']),
    }))
    .filter((r) => r.id);
}

export interface KindSummary {
  readonly kind: DocumentKind;
  readonly label: string;
  readonly total: number;
  readonly active: number;
  /** The template documents of this kind print with; null prints the standard layout. */
  readonly defaultTemplate: TemplateRow | null;
  readonly templates: readonly TemplateRow[];
}

/** Each document kind: its templates (newest first) and which one prints. */
export function summarizeKinds(rows: readonly TemplateRow[]): KindSummary[] {
  return DOCUMENT_KINDS.map((kind) => {
    const templates = rows
      .filter((r) => r.category === kind.value)
      .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
    return {
      kind: kind.value,
      label: kind.label,
      total: templates.length,
      active: templates.filter((t) => t.isActive).length,
      defaultTemplate: templates.find((t) => t.isDefault && t.isActive) ?? null,
      templates,
    };
  });
}

/** The templates to list: one kind (every kind for ''), inactive ones only when asked, holding every word of the search. */
export function filterTemplates(
  rows: readonly TemplateRow[],
  kind: DocumentKind | '',
  showInactive: boolean,
  query = '',
): TemplateRow[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return rows.filter((r) => {
    if ((kind && r.category !== kind) || (!showInactive && !r.isActive)) return false;
    const text = `${r.name} ${r.description}`.toLowerCase();
    return words.every((word) => text.includes(word));
  });
}

/** What each sortable template column compares, for `sortRowsBy`: the name, the document's label, the last change. */
export const TEMPLATE_SORT: Readonly<Record<string, (row: TemplateRow) => string | number | null>> =
  {
    name: (row) => row.name,
    category: (row) => kindLabel(row.category),
    updated: (row) => {
      const at = Date.parse(row.updatedAt);
      return Number.isNaN(at) ? null : at;
    },
  };

export interface PartialRow {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly content: string;
}

export function readPartials(payload: unknown): PartialRow[] {
  const list = Array.isArray(payload)
    ? payload
    : payload &&
        typeof payload === 'object' &&
        Array.isArray((payload as Record<string, unknown>)['items'])
      ? ((payload as Record<string, unknown>)['items'] as unknown[])
      : [];
  return list
    .filter((r): r is Record<string, unknown> => !!r && typeof r === 'object')
    .map((r) => ({
      id: text(r['id']) || text(r['name']),
      name: text(r['name']),
      description: text(r['description']),
      content: typeof r['content'] === 'string' ? r['content'] : '',
    }))
    .filter((r) => r.name)
    .sort((a, b) => a.name.localeCompare(b.name));
}

/** Partials a template's markup calls (`{{> name}}`). */
export function partialsUsed(content: string): string[] {
  const names = new Set<string>();
  for (const match of content.matchAll(/\{\{~?>\s*([A-Za-z0-9_./-]+)/g)) names.add(match[1]!);
  return [...names].sort();
}

/* ── Industry packs ─────────────────────────────────────────────────── */

/** An app a pack turns on, and whether it is on for the company. */
interface PackApp {
  readonly id: string;
  readonly title: string;
  readonly enabled: boolean;
}

/** Something applying a pack creates in the company. */
interface PackBundle {
  readonly id: string;
  readonly kind: string;
  readonly name: string;
  readonly description: string;
}

export interface IndustryPack {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly industries: readonly string[];
  readonly apps: readonly PackApp[];
  readonly bundles: readonly PackBundle[];
}

/** What each bundle kind is called on screen. */
export const BUNDLE_KINDS: Readonly<Record<string, string>> = {
  receipt_template: 'Receipt template',
  logic: 'Business rule',
  workflow: 'Workflow',
};

const records = (value: unknown): Record<string, unknown>[] =>
  Array.isArray(value)
    ? value.filter((r): r is Record<string, unknown> => !!r && typeof r === 'object')
    : [];

/** `GET /plugins/packs` → the packs, with whether each app is on. */
export function readIndustryPacks(payload: unknown): IndustryPack[] {
  const packs =
    payload && typeof payload === 'object' ? (payload as Record<string, unknown>)['packs'] : null;
  return records(packs)
    .map((p) => ({
      id: text(p['id']),
      name: text(p['name']) || text(p['id']),
      description: text(p['description']),
      industries: Array.isArray(p['industries']) ? p['industries'].map(text).filter(Boolean) : [],
      apps: records(p['apps'])
        .map((a) => ({
          id: text(a['id']),
          title: text(a['title']) || text(a['id']),
          enabled: a['enabled'] === true,
        }))
        .filter((a) => a.id),
      bundles: records(p['bundles'])
        .map((b) => ({
          id: text(b['id']),
          kind: text(b['kind']),
          name: text(b['name']) || text(b['id']),
          description: text(b['description']),
        }))
        .filter((b) => b.id),
    }))
    .filter((p) => p.id);
}

/** `failed`: an error the server logged; the items before it stay applied and applying again retries it. */
export type PackItemStatus = 'applied' | 'already_present' | 'skipped' | 'failed';

/** What applying a pack did to one app or bundle. */
export interface PackItemResult {
  readonly id: string;
  readonly kind: string;
  readonly name: string;
  readonly status: PackItemStatus;
  readonly reason: string;
}

export interface PackApplyResult {
  readonly pack: string;
  readonly apps: readonly PackItemResult[];
  readonly bundles: readonly PackItemResult[];
}

const STATUSES: readonly PackItemStatus[] = ['applied', 'already_present', 'skipped', 'failed'];

function readItems(value: unknown): PackItemResult[] {
  return records(value)
    .map((r) => {
      const status = text(r['status']) as PackItemStatus;
      return {
        id: text(r['id']),
        kind: text(r['kind']),
        name: text(r['name']) || text(r['id']),
        status: STATUSES.includes(status) ? status : 'skipped',
        reason: text(r['reason']),
      };
    })
    .filter((r) => r.id);
}

/** `POST /plugins/packs/{id}/apply` → what applying did to each app and bundle. */
export function readPackApplyResult(payload: unknown): PackApplyResult {
  const body = payload && typeof payload === 'object' ? (payload as Record<string, unknown>) : {};
  return {
    pack: text(body['pack']),
    apps: readItems(body['apps']),
    bundles: readItems(body['bundles']),
  };
}

/** How many apps and bundles applying turned on or created, found in place, skipped, and failed. */
export function countPackResult(result: PackApplyResult): Record<PackItemStatus, number> {
  const counts: Record<PackItemStatus, number> = {
    applied: 0,
    already_present: 0,
    skipped: 0,
    failed: 0,
  };
  for (const item of [...result.apps, ...result.bundles]) counts[item.status] += 1;
  return counts;
}

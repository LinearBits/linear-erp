import { collectPages, type CollectedPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import type { RawFinanceMetrics } from '@erp/kit/insightsMetrics';
import {
  AUDIT_LIST_FIELDS,
  AUDIT_SEARCH_FIELDS,
  auditPeriodFilter,
  auditViewFilter,
  type AuditPeriod,
  type AuditView,
} from './auditLog';
import { inPeriod, periodFilter, type PivotPeriod } from './pivot';
import { pivotFields, type PivotEntity } from './pivotCatalog';
import type { RawInventoryStats, RawPayrollYear } from './reportsHub';

/** The pivot reads at most this many records (five pages of 200), newest first. */
export const PIVOT_PAGE_SIZE = 200;
export const PIVOT_MAX_PAGES = 5;

export async function loadPivotRecords(
  entity: PivotEntity,
  period: PivotPeriod,
  today: string,
  signal: AbortSignal,
): Promise<CollectedPages<ErpRecord>> {
  const filter = periodFilter(entity, period, today);
  const fields = pivotFields(entity);
  const read = await collectPages(
    (page, size) =>
      listEntities(entity.entity, { page, size, filter, fields, sort: '-created_at', signal }),
    { size: PIVOT_PAGE_SIZE, maxPages: PIVOT_MAX_PAGES },
  );
  // The filter's bound can reach into the day before the period (see periodFilter).
  const items = inPeriod(read.items, entity, period, today);
  return { ...read, items, total: read.total - (read.items.length - items.length) };
}

export const AUDIT_PAGE_SIZE = 50;

export interface AuditScope {
  readonly user?: string;
  readonly entity?: string;
  readonly item?: string;
  readonly q?: string;
}

export interface AuditQuery extends AuditScope {
  readonly view: AuditView;
  readonly period: AuditPeriod;
  readonly q: string;
  readonly page: number;
}

function auditFilter(query: Pick<AuditQuery, 'view' | 'period'> & AuditScope, now: Date) {
  return {
    ...auditViewFilter(query.view),
    ...auditPeriodFilter(query.period, now),
    ...(query.user && { user_id: query.user }),
    ...(query.entity && { entity_type: query.entity }),
    ...(query.entity && query.item && { entity_id: query.item }),
  };
}

export function loadAuditPage(
  query: AuditQuery,
  now: Date,
  signal: AbortSignal,
): Promise<EntityPage> {
  return listEntities('AuditLog', {
    page: query.page,
    size: AUDIT_PAGE_SIZE,
    sort: '-created_at',
    q: query.q,
    searchFields: AUDIT_SEARCH_FIELDS,
    filter: auditFilter(query, now),
    fields: AUDIT_LIST_FIELDS,
    signal,
  });
}

/** Up to 1,000 entries of the current view, for the CSV download. */
export function loadAuditExport(
  query: AuditQuery,
  now: Date,
  signal?: AbortSignal,
): Promise<CollectedPages<ErpRecord>> {
  return collectPages(
    (page, size) =>
      listEntities('AuditLog', {
        page,
        size,
        sort: '-created_at',
        q: query.q,
        searchFields: AUDIT_SEARCH_FIELDS,
        filter: auditFilter(query, now),
        fields: AUDIT_LIST_FIELDS,
        signal,
      }),
    { size: 200, maxPages: 5 },
  );
}

/** One-row reads for the audit tiles: how many entries match each view in the period. */
export async function loadAuditCounts(
  period: AuditPeriod,
  now: Date,
  signal: AbortSignal,
  scope: AuditScope = {},
): Promise<Readonly<Record<'all' | 'update' | 'failed' | 'serious', number>>> {
  const count = async (view: AuditView) =>
    (
      await listEntities('AuditLog', {
        size: 1,
        filter: auditFilter({ ...scope, view, period }, now),
        q: scope.q,
        searchFields: AUDIT_SEARCH_FIELDS,
        fields: ['id'],
        signal,
      })
    ).total;
  const [all, update, failed, serious] = await Promise.all([
    count('all'),
    count('update'),
    count('failed'),
    count('serious'),
  ]);
  return { all, update, failed, serious };
}

export function loadFinanceMetrics(signal: AbortSignal): Promise<RawFinanceMetrics> {
  return callErpFunction<RawFinanceMetrics>('getFinanceMetrics', {}, signal);
}

export function loadInventoryStats(signal: AbortSignal): Promise<RawInventoryStats> {
  return callErpFunction<RawInventoryStats>('getInventoryHubStats', {}, signal);
}

export function loadPayrollYear(year: number, signal: AbortSignal): Promise<RawPayrollYear> {
  return callErpFunction<RawPayrollYear>('getPayrollYearSummary', { year }, signal);
}

/** The chart of accounts' codes and names; empty when it cannot be read, so lines show by id. */
export async function loadAccountRows(signal: AbortSignal): Promise<readonly ErpRecord[]> {
  try {
    const page = await listEntities('Account', {
      size: 500,
      sort: 'account_code',
      fields: ['id', 'account_code', 'account_name'],
      signal,
    });
    return page.items;
  } catch {
    return [];
  }
}

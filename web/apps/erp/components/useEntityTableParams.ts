import { useCallback, useMemo } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import {
  formatFieldValue,
  humanize,
  nounInSentence,
  recordStatus,
  tableFields,
  titleFieldOf,
  type ErpEntityAction,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { TEMPLATE_PARAM } from '@erp/kit/templateLinks';
import { actionWhenFields } from '@erp/kit/actionRules';
import type { FieldValueContext } from './FieldValue';
import {
  boardField,
  FILTER_PARAM_PREFIX,
  filterableFields,
  filterParam,
  readFilters,
  type ErpFilterValue,
} from '@erp/kit/entityViews';
import { serverFilters } from '@erp/kit/customFields';
import { groupableFields } from '@erp/kit/groupRows';
import { isSortable } from '@erp/kit/sortFields';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import type { SortValue } from './DataTable';
import { ARCHIVED_PARAM } from './ArchivedOnlyEmpty';
import { viewSearch } from './EntityViewsMenu';

export const PAGE_SIZE = 25;
export const PAGE_SIZES = [25, 50, 100];
export type EntityLayout = 'table' | 'cards' | 'board' | 'review';
/** The board reads this many records at once (every status). */
export const BOARD_SIZE = 200;
/** CSV export reads the filtered view in pages of this size, up to EXPORT_LIMIT rows. */
export const EXPORT_PAGE = 200;
export const EXPORT_LIMIT = 2000;
export const ALL = '';
/** `?status=all` keeps "All" when the surface opens on another tab by default. */
const ALL_PARAM = 'all';
export const OTHER_BOARD_STATUS = '__other_status__';
export const NUMERIC = new Set(['number', 'integer', 'money', 'percent']);

export type SheetState =
  | { readonly kind: 'closed' }
  | { readonly kind: 'detail'; readonly record: ErpRecord }
  | {
      readonly kind: 'form';
      readonly record: ErpRecord | null;
      /** Starting values when the form duplicates another record. */
      readonly seed?: ErpRecord | undefined;
      readonly templateId?: string | undefined;
    }
  | {
      readonly kind: 'action';
      readonly record: ErpRecord;
      readonly action: ErpEntityAction;
      readonly reasonPrompt: { readonly label: string; readonly required: boolean } | null;
      readonly error: string | null;
    };

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** Human display label for a record (its title field, else "<Status> <noun> · <date>"). */
export function resolveRecordTitle(
  surface: ErpEntitySurface,
  record: ErpRecord,
  context: FieldValueContext,
): string {
  const titleKey = titleFieldOf(surface);
  const field = surface.fields.find((f) => f.key === titleKey);
  const text = field ? formatFieldValue(field, record, context) : '';
  if (text) return text;
  const status = recordStatus(surface, record);
  const statusField = surface.fields.find((f) => f.key === (surface.statusField ?? 'status'));
  const statusText = status
    ? (statusField?.options?.find((o) => o.value.toLowerCase() === status)?.label ??
      humanize(status))
    : '';
  const base = statusText ? `${statusText} ${nounInSentence(surface.noun)}` : surface.noun;
  const dateField = surface.fields.find(
    (f) => (f.type === 'date' || f.type === 'datetime') && record[f.key],
  );
  const when = dateField ? formatFieldValue(dateField, record, context) : '';
  return when ? `${base} · ${when}` : base;
}

/** A link can name a field the company has since retired: the list then keeps its own order. */
function sortsBy(surface: ErpEntitySurface, sort: string): boolean {
  const key = sort.replace(/^-/, '');
  return (
    isSortable(surface.entity, sort) &&
    (!isCustomFieldKey(key) || surface.fields.some((f) => f.key === key))
  );
}

/**
 * The list's view state lives in the URL (`?status=&q=&sort=&page=&record=`),
 * so a filtered list or an open record is a link a colleague can follow.
 * `?archived=1` lists archived records beside the active ones.
 */
export function useEntityTableParams(surface: ErpEntitySurface, tabValues: readonly string[]) {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const { state } = useLocation();
  const filterFields = useMemo(() => filterableFields(surface), [surface]);
  const filters = useMemo(() => readFilters(params, filterFields), [params, filterFields]);
  const listFilters = useMemo(() => serverFilters(filters, filterFields), [filters, filterFields]);
  const groupByFields = useMemo(() => groupableFields(surface), [surface]);
  const rawView = params.get('view');
  const mode: 'table' | 'cards' | 'board' =
    rawView === 'board' && boardField(surface) ? 'board' : rawView === 'cards' ? 'cards' : 'table';
  const reviewByDefault = surface.entity === 'ApprovalWorkflow';
  const layout: EntityLayout =
    rawView === 'review' || (rawView === null && reviewByDefault) ? 'review' : mode;
  const explicitView =
    rawView === 'table' || rawView === 'cards' || rawView === 'board' || layout === 'review';
  const rawGroup = params.get('group');
  const groupBy = rawGroup && groupByFields.some((f) => f.key === rawGroup) ? rawGroup : null;
  const fixedStatus = surface.baseFilter && (surface.statusField ?? 'status') in surface.baseFilter;
  const defaultStatus = fixedStatus ? ALL : (surface.initialStatus ?? tabValues[0] ?? ALL);
  const rawStatus = params.get('status');
  const status =
    rawStatus === null
      ? defaultStatus
      : rawStatus === ALL_PARAM
        ? ALL
        : tabValues.includes(rawStatus)
          ? rawStatus
          : defaultStatus;
  const rawSort = params.get('sort');
  const sort: SortValue = rawSort && sortsBy(surface, rawSort) ? rawSort : surface.defaultSort;
  const rawPage = Number(params.get('page'));
  const page = Number.isSafeInteger(rawPage) && rawPage > 0 ? rawPage - 1 : 0;
  const rawSize = Number(params.get('size'));
  const pageSize = PAGE_SIZES.includes(rawSize) ? rawSize : PAGE_SIZE;
  const q = params.get('q') ?? '';
  const record = params.get('record');
  const wantsNew = params.get('new') === '1';
  const wantedTemplate = params.get(TEMPLATE_PARAM);
  const showArchived = params.get(ARCHIVED_PARAM) === '1';
  const openedFromGrid = state?.erpRecordSheet === true;

  const update = useCallback(
    (patch: Readonly<Record<string, string | null>>, resetPage = true) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          for (const [key, value] of Object.entries(patch)) {
            if (value === null || value === '') next.delete(key);
            else next.set(key, value);
          }
          if (resetPage) next.delete('page');
          return next;
        },
        { replace: true, state },
      );
    },
    [setParams, state],
  );

  return {
    status,
    defaultStatus,
    sort,
    page,
    pageSize,
    q,
    record,
    wantsNew,
    wantedTemplate,
    showArchived,
    filterFields,
    filters,
    listFilters,
    groupByFields,
    groupBy,
    mode,
    layout,
    explicitView,
    searchFor: (draft: string) => {
      const next = new URLSearchParams(params);
      if (draft.trim()) next.set('q', draft.trim());
      else next.delete('q');
      return viewSearch(next);
    },
    setFilter: (key: string, value: ErpFilterValue | null) => update(filterParam(key, value)),
    setGroupBy: (key: string | null) => update({ group: key }, false),
    clearFilters: () =>
      update(Object.fromEntries(filterFields.map((f) => [`${FILTER_PARAM_PREFIX}${f.key}`, null]))),
    clearSearchAndFilters: () =>
      update({
        q: null,
        status: null,
        [ARCHIVED_PARAM]: null,
        ...Object.fromEntries(filterFields.map((f) => [`${FILTER_PARAM_PREFIX}${f.key}`, null])),
      }),
    setMode: (value: EntityLayout) =>
      update({ view: value === (reviewByDefault ? 'review' : 'table') ? null : value }),
    applySearch: (saved: string) =>
      setParams(
        (prev) => {
          const next = new URLSearchParams(saved);
          const open = prev.get('record');
          if (open) next.set('record', open);
          return next;
        },
        { replace: true, state },
      ),
    clearNew: () => update({ new: null, [TEMPLATE_PARAM]: null }, false),
    setShowArchived: (on: boolean) => update({ [ARCHIVED_PARAM]: on ? '1' : null }),
    setStatus: (value: string) =>
      update({ status: value === defaultStatus ? null : value === ALL ? ALL_PARAM : value }),
    setSort: (value: SortValue) =>
      update({ sort: value && value !== surface.defaultSort ? value : null }),
    setPage: (value: number) => update({ page: value > 0 ? String(value + 1) : null }, false),
    setPageSize: (size: number) => update({ size: size === PAGE_SIZE ? null : String(size) }),
    setQuery: (value: string) => update({ q: value.trim() || null }),
    setRecord: (id: string | null) => {
      if (id === record) return;
      if (!id && openedFromGrid) {
        void navigate(-1);
        return;
      }
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (id) next.set('record', id);
          else next.delete('record');
          return next;
        },
        {
          replace: Boolean(record),
          state: id ? { ...state, erpRecordSheet: !record || openedFromGrid } : state,
        },
      );
    },
  };
}

/**
 * The columns the table reads: what it shows, and what its rows' actions
 * depend on. A list that shows archived records reads which rows those are.
 */
export function tableReadFields(
  surface: ErpEntitySurface,
  statusKey: string,
  withArchived = false,
): string[] {
  const fields = tableFields(surface);
  const keys = new Set<string>(['id', titleFieldOf(surface), ...fields.map((f) => f.key)]);
  const switches = fields.filter((field) => field.type === 'boolean' && !field.readOnly);
  if (switches.length) keys.add('updated_at');
  if (withArchived) keys.add('archived');
  if (
    (surface.actions?.length || switches.some((field) => field.editableIn)) &&
    surface.fields.some((f) => f.key === statusKey)
  )
    keys.add(statusKey);
  for (const key of actionWhenFields(surface.actions ?? [])) keys.add(key);
  // A built-in row offers no edit, delete or archive: the list must know which rows are.
  for (const key of Object.keys(surface.lockedWhen ?? {})) keys.add(key);
  for (const field of fields) {
    const currencyKey = field.type === 'money' ? (field.currencyField ?? 'currency') : null;
    if (currencyKey && surface.fields.some((f) => f.key === currencyKey)) keys.add(currencyKey);
  }
  return [...keys];
}

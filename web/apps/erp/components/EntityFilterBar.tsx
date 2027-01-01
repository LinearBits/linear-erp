import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeftIcon, ListFilterIcon, XIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { isTypedFilter } from '@erp/kit/customFields';
import type { ErpEntityField } from '@erp/kit/entity';
import {
  filterOptions,
  filterValueLabel,
  type ErpFilters,
  type ErpFilterValue,
} from '@erp/kit/entityViews';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ErpMenu } from './ErpMenu';
import { focusLost, useFocusRescue, type FocusTarget } from './focusRescue';
import { OperatorSymbolBadge } from './OperatorSymbolBadge';
import { RefPicker } from './RefPicker';
import { ScrollFade } from './ScrollFade';
import { ToneDot } from './ToneDot';
import { TypedFilterForm } from './TypedFilterForm';

/** What the list's other filters and search are, so option counts match the rows. */
export interface FilterCountScope {
  readonly entity: string;
  readonly filter: Readonly<Record<string, unknown>>;
  readonly q: string;
  readonly searchFields?: readonly string[] | undefined;
}

/** How many records each option would leave, one tiny read per option. */
function useOptionCounts(field: ErpEntityField | null, scope: FilterCountScope | undefined) {
  const countable = field && scope && (field.type === 'enum' || field.type === 'boolean');
  const options = countable ? filterOptions(field) : [];
  const base = countable
    ? Object.fromEntries(Object.entries(scope.filter).filter(([key]) => key !== field.key))
    : {};
  return useErpResource<Readonly<Record<string, number>>>(
    countable
      ? `entity:${scope.entity}:filter-counts:${field.key}:${JSON.stringify(base)}:${scope.q}`
      : null,
    async (signal) => {
      const counts = await Promise.all(
        options.map(async (option) => {
          const value = field?.type === 'boolean' ? option.value === 'true' : option.value;
          const page = await listEntities(scope!.entity, {
            page: 1,
            size: 1,
            q: scope!.q,
            searchFields: scope!.searchFields,
            filter: { ...base, [field!.key]: value },
            fields: ['id'],
            signal,
          });
          return [option.value, page.total] as const;
        }),
      );
      return Object.fromEntries(counts);
    },
  );
}

const ROW = cn(
  chromeText.sm,
  focusRing,
  'flex w-full items-center gap-2 rounded px-1.5 py-1 text-start text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
);

/**
 * Picks a field, then a value: enums and flags from their options, references
 * by search, the company's own texts, numbers and dates by typing. Choosing a field focuses its back button; going back focuses the
 * field it came from.
 */
export function EntityFilterMenu({
  fields,
  filters,
  onChange,
  countScope,
}: {
  readonly fields: readonly ErpEntityField[];
  readonly filters: ErpFilters;
  readonly onChange: (key: string, value: ErpFilterValue | null) => void;
  /** Counts each option against the list's other filters. */
  readonly countScope?: FilterCountScope | undefined;
}) {
  const [picking, setPicking] = useState<ErpEntityField | null>(null);
  const [fieldQuery, setFieldQuery] = useState('');
  const optionCounts = useOptionCounts(picking, countScope);
  const refLabels = useRefLabels(fields, [filters]);
  const needle = fieldQuery.trim().toLocaleLowerCase();
  const visibleFields = fields.filter((field) => field.label.toLocaleLowerCase().includes(needle));
  const viewRef = useRef<HTMLElement | null>(null);
  const focusNext = useRef<string | null>(null);
  useLayoutEffect(() => {
    const key = focusNext.current;
    focusNext.current = null;
    if (key === null || !focusLost()) return;
    const targets = viewRef.current?.querySelectorAll<HTMLElement>('[data-filter-focus]') ?? [];
    [...targets].find((target) => target.dataset['filterFocus'] === key)?.focus();
  }, [picking]);
  const active = Object.keys(filters).length;
  if (fields.length === 0) return null;
  return (
    <ErpMenu
      label="Filter the list"
      align="start"
      icon={<ListFilterIcon aria-hidden="true" className="size-3.5" />}
      text={active ? `Filter · ${active}` : 'Filter'}
    >
      {(close) =>
        picking ? (
          <div
            ref={(node) => {
              viewRef.current = node;
            }}
            className="flex w-64 flex-col gap-1"
          >
            <button
              tabIndex={0}
              type="button"
              data-filter-focus="back"
              className={cn(ROW, 'text-ink3')}
              onClick={() => {
                focusNext.current = picking.key;
                setPicking(null);
              }}
            >
              <ArrowLeftIcon aria-hidden="true" className="size-3.5" />
              {picking.label}
            </button>
            {picking.type === 'ref' && picking.refEntity ? (
              <div className="px-1 pb-1">
                <RefPicker
                  entity={picking.refEntity}
                  filter={picking.refFilter}
                  name={`filter-${picking.key}`}
                  label={picking.label}
                  value={
                    typeof filters[picking.key] === 'string' ? String(filters[picking.key]) : ''
                  }
                  placeholder={`Find a ${picking.label.toLowerCase()}`}
                  onChange={(id) => {
                    onChange(picking.key, id || null);
                    if (id) {
                      setPicking(null);
                      close();
                    }
                  }}
                />
              </div>
            ) : isTypedFilter(picking) ? (
              <TypedFilterForm
                field={picking}
                value={String(filters[picking.key] ?? '')}
                onApply={(value) => {
                  onChange(picking.key, value);
                  setPicking(null);
                  close();
                }}
              />
            ) : (
              <ul className="flex max-h-72 flex-col gap-0.5 overflow-y-auto">
                {filterOptions(picking).map((option) => {
                  const value: ErpFilterValue =
                    picking.type === 'boolean' ? option.value === 'true' : option.value;
                  const selected = filters[picking.key] === value;
                  return (
                    <li key={option.value}>
                      <button
                        tabIndex={0}
                        type="button"
                        aria-pressed={selected}
                        className={cn(ROW, selected && 'bg-[var(--eh-soft)] font-medium text-ink')}
                        onClick={() => {
                          onChange(picking.key, selected ? null : value);
                          setPicking(null);
                          close();
                        }}
                      >
                        <ToneDot tone={option.tone ?? 'neutral'} />
                        <span className="flex-1 truncate">{option.label}</span>
                        {optionCounts.data?.[option.value] !== undefined && (
                          <span
                            className={cn(
                              chromeText.xs,
                              'tabular-nums',
                              optionCounts.data[option.value] ? 'text-ink2' : 'text-ink3',
                            )}
                          >
                            {optionCounts.data[option.value]!.toLocaleString()}
                          </span>
                        )}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>
        ) : (
          <div
            ref={(node) => {
              viewRef.current = node;
            }}
            className="flex w-56 max-w-full flex-col gap-1"
          >
            <p className="heading-meta px-1.5 text-foreground-lighter">Filter by</p>
            {fields.length > 1 && (
              <input
                type="search"
                aria-label="Find a filter field"
                placeholder="Find a filter field"
                value={fieldQuery}
                onChange={(event) => setFieldQuery(event.target.value)}
                className={cn(
                  INPUT_CLS,
                  'min-w-0 border-border-control bg-field hover:border-border-control-hover',
                )}
              />
            )}
            <ul
              className="flex max-h-64 flex-col gap-0.5 overflow-y-auto"
              aria-label="Filter fields"
            >
              {visibleFields.map((field) => {
                const value = filters[field.key];
                const applied =
                  value === undefined
                    ? null
                    : field.type === 'ref'
                      ? (refLabels.get(String(value)) ?? 'Selected')
                      : filterValueLabel(field, value);
                return (
                  <li key={field.key}>
                    <button
                      tabIndex={0}
                      type="button"
                      data-filter-focus={field.key}
                      className={ROW}
                      onClick={() => {
                        focusNext.current = 'back';
                        setPicking(field);
                      }}
                    >
                      <span className="min-w-0 flex-1 wrap-anywhere">{field.label}</span>
                      {applied !== null && (
                        <span
                          className={cn(
                            chromeText.xs,
                            'max-w-[50%] wrap-anywhere text-end font-medium text-[var(--eh-ink)]',
                          )}
                        >
                          <span className="sr-only">Selected value </span>
                          {applied}
                        </span>
                      )}
                    </button>
                  </li>
                );
              })}
            </ul>
            {visibleFields.length === 0 && (
              <p role="status" className={cn(chromeText.xs, 'px-1.5 py-1 text-ink3')}>
                No filter fields match “{fieldQuery.trim()}”.
              </p>
            )}
          </div>
        )
      }
    </ErpMenu>
  );
}

/**
 * One removable chip per active filter, plus "Clear" when there are several.
 * Removing a chip moves focus to the chip now in its place; removing the last
 * one, or Clear, moves it to `fallback` (the list's Filter button).
 */
export function EntityFilterChips({
  fields,
  filters,
  onChange,
  onClear,
  fallback,
}: {
  readonly fields: readonly ErpEntityField[];
  readonly filters: ErpFilters;
  readonly onChange: (key: string, value: ErpFilterValue | null) => void;
  readonly onClear: () => void;
  /** Where focus goes once no chip is left. */
  readonly fallback?: FocusTarget;
}) {
  const active = fields.filter((field) => filters[field.key] !== undefined);
  const labelRows = useMemo(() => [filters], [filters]);
  const refLabels = useRefLabels(active, labelRows);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback });
  if (active.length === 0) return null;
  return (
    <ScrollFade className="mb-2.5">
      <ul
        ref={listRef}
        className="flex flex-nowrap items-center gap-1.5 sm:flex-wrap"
        aria-label="Active filters"
      >
        {active.map((field) => {
          const value = filters[field.key]!;
          const text =
            field.type === 'ref'
              ? (refLabels.get(String(value)) ?? String(value))
              : filterValueLabel(field, value);
          return (
            <li key={field.key} className="shrink-0">
              <span
                className={cn(
                  chromeText.xs,
                  RADIUS_CTRL,
                  'inline-flex items-center gap-1.5 border border-[var(--eh-line)] bg-[var(--eh-soft)] py-0.5 pe-0.5 ps-2 text-ink',
                )}
              >
                <span className="text-ink3">{field.label}</span>
                {field.type === 'text' ? (
                  <span className="text-ink3">contains</span>
                ) : isTypedFilter(field) ? null : (
                  <OperatorSymbolBadge operator="eq" />
                )}
                <span className="max-w-48 truncate font-medium" title={text}>
                  {text}
                </span>
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Remove the ${field.label.toLowerCase()} filter`}
                  onClick={() => onChange(field.key, null)}
                  className={cn(
                    focusRing,
                    'grid size-5 place-items-center rounded text-ink3 hover:bg-surface-100 hover:text-ink',
                  )}
                >
                  <XIcon aria-hidden="true" className="size-3" />
                </button>
              </span>
            </li>
          );
        })}
        {active.length > 1 && (
          <li className="shrink-0">
            <button
              tabIndex={0}
              type="button"
              onClick={onClear}
              className={cn(
                chromeText.xs,
                focusRing,
                'rounded px-1.5 py-0.5 font-medium text-[var(--eh-ink)] hover:bg-surface-200',
              )}
            >
              Clear filters
            </button>
          </li>
        )}
      </ul>
    </ScrollFade>
  );
}

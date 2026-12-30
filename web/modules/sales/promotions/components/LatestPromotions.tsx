import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayersIcon, ListIcon, PlusIcon, Rows3Icon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, showingOf } from '@erp/kit/format';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpGrid, ErpSection, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { promotionStatusOption, usageStatus, usesRemaining } from '../lib/promotionsHub';
import { PROMOTION_STATUSES, PROMOTION_TYPES } from '../lib/statuses';
import { PromoDay, PromoRow, rulesPath } from './PromoList';

type View = 'list' | 'table';
const VIEWS: readonly View[] = ['list', 'table'];
const SHOWN = 10;
const ENDED = new Set(['expired', 'cancelled']);

/**
 * The newest promotions as a two-column list or a table, each opening its
 * rules, with how many of all promotions they are.
 */
export function LatestPromotions({
  rows,
  total,
  loading,
  ruleOf,
  newPath,
}: {
  readonly rows: readonly ErpRecord[];
  /** Every promotion there is, beyond the rows read. */
  readonly total: number;
  readonly loading: boolean;
  readonly ruleOf: (row: ErpRecord) => string;
  /** Where "New promotion" goes; absent without create access. */
  readonly newPath?: string | undefined;
}) {
  const navigate = useNavigate();
  const [view, setView] = useViewMode<View>(VIEWS, 'list', 'latestView');
  const [hideEnded, setHideEnded] = useScreenPref<boolean>('hideEnded', false);
  const [query, setQuery] = useQueryText('q');
  const [status, setStatus] = useQueryParam('status', '');
  const [type, setType] = useQueryParam('type', '');
  const [usage, setUsage] = useQueryParam('usage', '');
  const [limit, setLimit] = useState(SHOWN);
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || status || type || usage);
  const matched = useMemo(
    () =>
      rows.filter((row) => {
        const state = String(row['status'] ?? '').toLowerCase();
        if (hideEnded && ENDED.has(state)) return false;
        if (status && status !== state) return false;
        if (type && type !== row['promotion_type']) return false;
        if (usage && usage !== usageStatus(row)) return false;
        return (
          !term ||
          [row['name'], row['coupon_code']].some((value) =>
            String(value ?? '')
              .toLowerCase()
              .includes(term),
          )
        );
      }),
    [rows, hideEnded, term, status, type, usage],
  );
  const shown = matched.slice(0, limit);
  const clear = () => {
    setQuery('');
    setStatus(null, { resets: ['type', 'usage'] });
    setLimit(SHOWN);
    setHideEnded(false);
  };
  const hiddenOnly = rows.length > 0 && shown.length === 0 && !filtered;
  const empty = filtered
    ? noMatchesEmpty({
        query,
        onClear: clear,
        hint: 'Try a different name, coupon code or filter.',
      })
    : hiddenOnly
      ? noMatchesEmpty({
          icon: <LayersIcon />,
          title: 'No running promotions',
          hint: 'The latest promotions have all expired or been cancelled.',
          clearLabel: 'Show ended',
          onClear: () => setHideEnded(false),
        })
      : {
          icon: <LayersIcon />,
          title: 'No promotions yet',
          hint: 'Create one, then set its tiers and who it is for under its rules.',
          action: newPath && (
            <ButtonLink to={newPath} size="xs" icon={<PlusIcon className="size-3" />}>
              New promotion
            </ButtonLink>
          ),
        };
  const columns: readonly DataTableColumn<ErpRecord>[] = [
    { key: 'name', header: 'Promotion', render: (row) => String(row['name'] ?? 'Promotion') },
    { key: 'rule', header: 'Rule', render: ruleOf },
    {
      key: 'ends',
      header: 'Ends',
      render: (row) =>
        isoDayOf(row['ends_at']) ? (
          <span className="whitespace-nowrap tabular-nums">
            <PromoDay value={row['ends_at']} />
          </span>
        ) : (
          '—'
        ),
    },
    {
      key: 'uses',
      header: 'Uses',
      align: 'right',
      render: (row) => (
        <span className="erp-num">
          {formatCount(Number(row['current_uses']) || 0)}
          {usesRemaining(row) !== null && ` / ${formatCount(Number(row['max_uses']))}`}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (row) => <StatusChip option={promotionStatusOption(row['status'])} />,
    },
  ];

  return (
    <ErpSection
      title="Latest promotions"
      icon={LayersIcon}
      landmark
      resetKeys={[view, hideEnded, term, status, type, usage]}
      actions={
        <>
          <ErpSwitch
            label="Hide ended"
            checked={hideEnded}
            onChange={(next) => {
              setHideEnded(next);
              setLimit(SHOWN);
            }}
          />
          <ViewToggle<View>
            label="Show latest promotions as"
            value={view}
            onChange={setView}
            options={[
              { value: 'list', label: 'List', icon: ListIcon },
              { value: 'table', label: 'Table', icon: Rows3Icon },
            ]}
          />
          <SeeAll to={erpModulePath('promotions', 'all')}>All promotions</SeeAll>
        </>
      }
      bodyClassName={view === 'table' ? undefined : 'p-1.5'}
    >
      {rows.length > 0 && (
        <ErpToolbar
          label="Filter latest promotions"
          print="params"
          start={
            <>
              <SearchField
                label="Search promotions"
                placeholder="Promotion or coupon code"
                className="w-56 max-w-full"
                value={query}
                slashFocus
                onChange={(value) => {
                  setQuery(value);
                  setLimit(SHOWN);
                }}
              />
              <select
                aria-label="Promotion status"
                value={status}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => {
                  const value = event.target.value;
                  if (ENDED.has(value)) setHideEnded(false);
                  setStatus(value);
                  setLimit(SHOWN);
                }}
              >
                <option value="">All statuses</option>
                {PROMOTION_STATUSES.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
              <select
                aria-label="Rule type"
                value={type}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => {
                  setType(event.target.value);
                  setLimit(SHOWN);
                }}
              >
                <option value="">All rule types</option>
                {PROMOTION_TYPES.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
              <select
                aria-label="Usage limit"
                value={usage}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => {
                  setUsage(event.target.value);
                  setLimit(SHOWN);
                }}
              >
                <option value="">All limits</option>
                <option value="low">20% or fewer uses left</option>
                <option value="exhausted">Limit reached</option>
                <option value="available">More than 20% left</option>
                <option value="uncapped">Unlimited uses</option>
              </select>
            </>
          }
          end={
            <>
              {filtered && matched.length > 0 && (
                <Btn variant="quiet" onClick={clear}>
                  Clear filters
                </Btn>
              )}
              <ReportCsvButton
                title="Latest promotions"
                label="Download promotions"
                csvOnly
                disabled={!matched.length || loading}
                header={[
                  'Promotion',
                  'Rule',
                  'Status',
                  'Starts',
                  'Ends',
                  'Uses',
                  'Limit',
                  'Remaining',
                ]}
                rows={() =>
                  matched.map((row) => [
                    String(row['name'] ?? ''),
                    ruleOf(row),
                    promotionStatusOption(row['status']).label,
                    isoDayOf(row['starts_at']) ?? '',
                    isoDayOf(row['ends_at']) ?? '',
                    Number(row['current_uses']) || 0,
                    Number(row['max_uses']) || '',
                    usesRemaining(row) ?? '',
                  ])
                }
              />
            </>
          }
        />
      )}
      {view === 'table' ? (
        <DataTable
          label="Latest promotions"
          columns={columns}
          rows={shown}
          rowKey={(row, i) => String(row.id ?? i)}
          loading={loading}
          onRowActivate={(row) => void navigate(rulesPath(row))}
          empty={empty}
        />
      ) : loading ? (
        <Skeleton className="m-1.5 h-24" ariaLabel="Loading latest promotions" />
      ) : shown.length === 0 ? (
        <EmptyState className="py-6" {...empty} />
      ) : (
        <ErpGrid as="ul" min="22rem" label="Latest promotions" className="gap-x-3 gap-y-0">
          {shown.map((row) => (
            <PromoRow
              key={String(row.id)}
              row={row}
              rule={ruleOf(row)}
              meta={
                usesRemaining(row) !== null
                  ? `${formatCount(usesRemaining(row) ?? 0)} left`
                  : undefined
              }
              badge={<StatusChip option={promotionStatusOption(row['status'])} />}
            />
          ))}
        </ErpGrid>
      )}
      {matched.length > shown.length && (
        <Btn variant="quiet" onClick={() => setLimit(limit + SHOWN)}>
          Show more promotions
        </Btn>
      )}
      {!loading && (filtered || hideEnded) && shown.length > 0 && (
        <p className={cn(chromeText.xs, 'px-2 py-1.5 text-ink3 tabular-nums')}>
          {showingOf(shown.length, matched.length, 'promotion')}
          {total > rows.length &&
            ` · Searched the latest ${formatCount(rows.length)} of ${formatCount(total)}`}
        </p>
      )}
      {!loading && !filtered && !hideEnded && total > shown.length && shown.length > 0 && (
        <p className={cn(chromeText.xs, 'px-2 py-1.5 text-ink3 tabular-nums')}>
          {showingOf(shown.length, total, 'promotion')}
        </p>
      )}
    </ErpSection>
  );
}

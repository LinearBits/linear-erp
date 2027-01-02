import { useCallback, useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { AwardIcon, CrownIcon, ListOrderedIcon, Table2Icon, UserPlusIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ViewToggle, type ViewToggleOption } from '@erp/components/PageKit';
import { Monogram, SeeAll } from '@erp/components/CommerceBlocks';
import { CUSTOMER_REF, customerProfilePath } from '../lib/customerLinks';
import type { ReadState } from '../lib/readState';

type MembersView = 'ranked' | 'table';
const VIEWS: readonly ViewToggleOption<MembersView>[] = [
  { value: 'ranked', label: 'Ranked list', icon: ListOrderedIcon },
  { value: 'table', label: 'Points table', icon: Table2Icon },
];
const VIEW_MODES = VIEWS.map((view) => view.value);

const pointsOf = (account: ErpRecord, key: string) => {
  const n = Number(account[key]);
  return Number.isFinite(n) ? n : 0;
};
const customerIdOf = (account: ErpRecord) => String(account['customer_id'] ?? '').trim();
const tierLabelOf = (account: ErpRecord) => String(account['tier'] ?? '').trim() || 'No tier';

function memberColumns(
  leaders: readonly ErpRecord[],
  nameOf: (account: ErpRecord) => string,
  pointValue: number,
  currency: string | undefined,
): DataTableColumn<ErpRecord>[] {
  const pts = (key: string) => (account: ErpRecord) => formatCount(pointsOf(account, key));
  const rank = new Map(leaders.map((account, i) => [account, i + 1]));
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'rank',
      header: '#',
      align: 'right',
      render: (account) => rank.get(account) ?? '',
    },
    {
      key: 'customer',
      header: 'Member',
      render: (account) => (
        <span className="flex min-w-0 items-center gap-2">
          <Monogram name={nameOf(account)} size="sm" />
          <span className="truncate text-ink">{nameOf(account)}</span>
        </span>
      ),
    },
    {
      key: 'tier',
      header: 'Tier',
      render: tierLabelOf,
    },
    { key: 'total_earned', header: 'Earned', align: 'right', render: pts('total_earned') },
    { key: 'total_redeemed', header: 'Redeemed', align: 'right', render: pts('total_redeemed') },
    { key: 'total_points', header: 'Balance', align: 'right', render: pts('total_points') },
  ];
  if (pointValue > 0) {
    columns.push({
      key: 'worth',
      header: 'Worth',
      align: 'right',
      render: (account) => formatMoney(pointsOf(account, 'total_points') * pointValue, currency),
    });
  }
  return columns;
}

/**
 * The accounts holding the most points, as a ranked list with balance bars or
 * as a table of earned, redeemed, and held points (with their worth when the
 * active program prices a point).
 */
export function TopMembersPanel({
  leaders,
  state,
  pointValue,
  currency,
}: {
  readonly leaders: readonly ErpRecord[];
  readonly state: ReadState;
  readonly pointValue: number;
  readonly currency: string | undefined;
}) {
  const navigate = useNavigate();
  const can = useErpCan();
  const [view, setView] = useViewMode<MembersView>(VIEW_MODES, 'ranked', 'members');
  const names = useRefLabels(CUSTOMER_REF, leaders);
  const nameOf = useCallback(
    (account: ErpRecord) => names.get(customerIdOf(account)) ?? 'Customer',
    [names],
  );
  const columns = useMemo(
    () => memberColumns(leaders, nameOf, pointValue, currency),
    [leaders, nameOf, pointValue, currency],
  );
  const topBalance = pointsOf(leaders[0] ?? {}, 'total_points');
  const flushTable = view === 'table' && !state.error && !state.loading && leaders.length > 0;

  return (
    <ErpSection
      title="Top members"
      icon={CrownIcon}
      landmark
      padded={!flushTable}
      actions={
        <>
          <ViewToggle label="Top members layout" options={VIEWS} value={view} onChange={setView} />
          <SeeAll to={erpModulePath('loyalty', 'accounts')}>All accounts</SeeAll>
        </>
      }
    >
      {state.error ? (
        <LoadFailed
          title="Could not load loyalty accounts."
          error={state.error}
          onRetry={state.onRetry}
          bare
        />
      ) : state.loading ? (
        <ErpStack tight>
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-9 w-full" />
          ))}
        </ErpStack>
      ) : leaders.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<AwardIcon />}
          title="No members yet"
          hint="Enrol customers under Loyalty accounts; checkout awards their points."
          action={
            can('loyalty_accounts:create') ? (
              <ButtonLink
                to={`${erpModulePath('loyalty', 'accounts')}?new=1`}
                icon={<UserPlusIcon aria-hidden="true" className="size-3.5" />}
              >
                Enrol a customer
              </ButtonLink>
            ) : undefined
          }
        />
      ) : view === 'table' ? (
        <DataTable
          label="Members by points balance"
          columns={columns}
          rows={leaders}
          rowKey={(account, i) => String(account.id ?? i)}
          onRowActivate={(account) => {
            const id = customerIdOf(account);
            if (id) void navigate(customerProfilePath(id));
          }}
          empty={{ title: 'No members yet' }}
        />
      ) : (
        <ol className="-mx-1.5 flex flex-col" aria-label="Members by points balance">
          {leaders.map((account, i) => {
            const customerId = customerIdOf(account);
            const name = nameOf(account);
            const balance = pointsOf(account, 'total_points');
            const rowClass = cn(
              focusRing,
              'flex min-h-10 items-center gap-2.5 rounded-[calc(var(--radius)-2px)] px-1.5 py-1.5',
              customerId && 'hover:bg-panel2',
            );
            const content = (
              <>
                <span className={cn(chromeText.xs, 'erp-num w-4 text-ink3')}>{i + 1}</span>
                <Monogram name={name} size="sm" />
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>{name}</span>
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                    {tierLabelOf(account)} · earned{' '}
                    {formatCount(pointsOf(account, 'total_earned'))}
                  </span>
                </span>
                <span className="flex w-24 shrink-0 flex-col items-end gap-1">
                  <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                    {countOf(balance, 'pt', 'pts')}
                  </span>
                  <span
                    aria-hidden="true"
                    className="h-1 rounded-full bg-[linear-gradient(90deg,var(--eh),var(--eh-2))] rtl:-scale-x-100"
                    style={{
                      width: `${topBalance > 0 ? Math.max(6, (balance / topBalance) * 100) : 0}%`,
                    }}
                  />
                </span>
              </>
            );
            return (
              <li key={String(account.id ?? i)}>
                {customerId ? (
                  <Link to={customerProfilePath(customerId)} className={rowClass}>
                    {content}
                  </Link>
                ) : (
                  <div className={rowClass}>{content}</div>
                )}
              </li>
            );
          })}
        </ol>
      )}
    </ErpSection>
  );
}

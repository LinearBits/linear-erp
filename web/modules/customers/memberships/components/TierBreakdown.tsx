import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { LayersIcon, ListIcon, PlusIcon, Table2Icon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatPercent } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  tierMembersHref,
  tierShares,
  withUntiered,
  type TierOrder,
  type TierShare,
} from '../lib/membershipsHub';
import { TierTable } from './TierTable';

const TIER_ORDERS: readonly TierOrder[] = ['members', 'level'];
const ORDER_OPTIONS = [
  { value: 'members', label: 'Most members' },
  { value: 'level', label: 'Tier level' },
] as const;

type TierView = 'list' | 'table';
const TIER_VIEWS: readonly TierView[] = ['list', 'table'];
const TIER_VIEW_OPTIONS = [
  { value: 'list', label: 'List', icon: ListIcon },
  { value: 'table', label: 'Table', icon: Table2Icon },
] as const;

function TierRow({ tier, list }: { readonly tier: TierShare; readonly list: string }) {
  return (
    <li>
      <Link
        to={tierMembersHref(list, tier.id)}
        className={cn(focusRing, 'flex flex-col gap-1 rounded px-1 py-0.5 hover:bg-panel2')}
      >
        <span className="flex items-baseline gap-2">
          <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>{tier.name}</span>
          {tier.discount > 0 && (
            <span className={cn(chromeText.xs, 'text-[var(--eh-ink)]')}>
              {`${formatPercent(tier.discount)} off`}
            </span>
          )}
          <span className={cn(chromeText.sm, 'erp-num w-14 font-medium text-ink')}>
            {formatCount(tier.count)}
          </span>
        </span>
        <Meter
          value={tier.share}
          max={1}
          height={5}
          tone="accent"
          label={`${formatPercent(tier.share * 100, 0)} of members`}
        />
      </Link>
    </li>
  );
}

/**
 * Members per tier with each tier's share, linking to the members holding it,
 * as bars or a table. The order, the view and whether empty tiers show are
 * remembered for the screen.
 */
export function TierBreakdown({
  tiers,
  counts,
  total,
  loading,
}: {
  readonly tiers: readonly ErpRecord[];
  /** Members per tier, in the order of `tiers`. */
  readonly counts: readonly number[];
  readonly total: number;
  /** The first read is on its way. */
  readonly loading: boolean;
}) {
  const can = useErpCan();
  const [order, setOrder] = useScreenPref<TierOrder>('tierOrder', 'members', {
    allowed: TIER_ORDERS,
  });
  const [view, setView] = useViewMode<TierView>(TIER_VIEWS, 'list', 'tierView');
  const [showEmpty, setShowEmpty] = useScreenPref<boolean>('emptyTiers', true);
  const rows = useMemo(() => {
    const all = withUntiered(tierShares(tiers, counts, total, order), total);
    return showEmpty ? all : all.filter((tier) => tier.count > 0);
  }, [tiers, counts, total, order, showEmpty]);
  const list = erpModulePath('memberships', 'members');
  const tiersPath = erpModulePath('memberships', 'tiers');

  return (
    <ErpSection
      title="Members by tier"
      count={loading ? undefined : tiers.length}
      description="Each tier's members and share; open one to see who holds it."
      actions={<SeeAll to={tiersPath}>Tiers</SeeAll>}
      landmark
      padded
      resetKeys={[order, view, showEmpty]}
    >
      {loading ? (
        <Skeleton className="h-24 w-full" ariaLabel="Loading tiers" />
      ) : tiers.length === 0 ? (
        <EmptyState
          icon={<LayersIcon />}
          title="No tiers yet"
          hint="Add tiers with their discount, then give members one."
          {...(can('membership_tiers:create')
            ? {
                action: (
                  <ButtonLink
                    to={`${tiersPath}?new=1`}
                    variant="primary"
                    icon={<PlusIcon className="size-3.5" />}
                  >
                    New tier
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : (
        <ErpStack tight>
          <ErpToolbar
            label="Tier options"
            start={
              <Segments<TierOrder>
                label="Order tiers by"
                options={ORDER_OPTIONS}
                value={order}
                onChange={setOrder}
              />
            }
            end={
              <>
                <ErpSwitch label="Empty tiers" checked={showEmpty} onChange={setShowEmpty} />
                <ViewToggle<TierView>
                  label="Tier view"
                  options={TIER_VIEW_OPTIONS}
                  value={view}
                  onChange={setView}
                />
              </>
            }
          />
          {rows.length === 0 ? (
            <EmptyState
              title="No member holds a tier yet."
              hint="Empty tiers are hidden."
              action={
                <Btn variant="ghost" onClick={() => setShowEmpty(true)}>
                  Show empty tiers
                </Btn>
              }
            />
          ) : view === 'table' ? (
            <TierTable rows={rows} total={total} list={list} />
          ) : (
            <ul aria-label="Members per tier" className="flex flex-col gap-2">
              {rows.map((tier) => (
                <TierRow key={tier.id || 'none'} tier={tier} list={list} />
              ))}
            </ul>
          )}
        </ErpStack>
      )}
    </ErpSection>
  );
}

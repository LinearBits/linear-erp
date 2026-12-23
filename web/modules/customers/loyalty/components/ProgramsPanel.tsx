import { PercentIcon, PlusIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { rewardRate } from '../lib/loyaltyHub';
import { programStatus } from '../lib/loyaltyOptions';
import type { ReadState } from '../lib/readState';

/**
 * Each program's earn rate, what a point is worth, and the share of spend it
 * pays back. A program that gives points no value says they can't be redeemed
 * under it, never a made-up worth.
 */
export function ProgramsPanel({
  programs,
  total,
  state,
  currency,
}: {
  readonly programs: readonly ErpRecord[] | undefined;
  /** Every program, when the list shows only the first page. */
  readonly total?: number | undefined;
  readonly state: ReadState;
  readonly currency: string | undefined;
}) {
  const can = useErpCan();
  const programsPath = erpModulePath('loyalty', 'programs');
  return (
    <ErpSection
      title="Programs"
      icon={PercentIcon}
      count={total ?? programs?.length}
      padded
      actions={<SeeAll to={programsPath}>Manage</SeeAll>}
    >
      {state.error ? (
        <LoadFailed
          title="Could not load programs."
          error={state.error}
          onRetry={state.onRetry}
          bare
        />
      ) : state.loading ? (
        <Skeleton className="h-16" />
      ) : !programs?.length ? (
        <EmptyState
          className="py-4"
          title="No programs"
          hint="A program sets how many points a purchase earns and what a point is worth."
          action={
            can('loyalty_programs:create') ? (
              <ButtonLink
                to={`${programsPath}?new=1`}
                icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
              >
                Add a program
              </ButtonLink>
            ) : undefined
          }
        />
      ) : (
        <ul className="flex flex-col gap-1">
          {programs.map((program) => {
            const rate = rewardRate(program);
            const value = Number(program['redemption_rate']) || 0;
            const perUnit = `${formatQuantity(Number(program['points_per_unit']) || 0)} pt per unit`;
            return (
              <li
                key={String(program.id)}
                className="flex items-center gap-2 rounded-[calc(var(--radius)-2px)] border border-edge px-2.5 py-2"
              >
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {String(program['name'] ?? 'Program')}
                  </span>
                  <span className={cn(chromeText.xs, 'block text-ink3')}>
                    {value > 0
                      ? `${perUnit} · a point is worth ${formatMoney(value, currency)}`
                      : `${perUnit} · points have no value, so they can’t be redeemed`}
                  </span>
                </span>
                {value > 0 && (
                  <span
                    className={cn(
                      chromeText.xs,
                      'erp-num shrink-0 rounded-full bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)]',
                    )}
                  >
                    {`${formatPercent(rate, rate < 10 ? 1 : 0)} back`}
                  </span>
                )}
                <StatusChip option={programStatus(program['status'])} />
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}

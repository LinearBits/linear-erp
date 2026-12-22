import type { ReactNode } from 'react';
import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { costTypeLabel, type LandedCostDetail } from '../lib/landedCost';
import { AllocationTable } from './LandedCostSheets';

/** One allocation: its cost lines with their total, and how they were spread over the receipt. */
export function AllocationDetail({
  detail,
  total,
  reference,
  money,
  notice,
}: {
  readonly detail: LandedCostDetail;
  readonly total: number;
  readonly reference: string;
  readonly money: (n: number) => string;
  /** Shown first: that the allocation was reversed, or the form that reverses it. */
  readonly notice?: ReactNode;
}) {
  return (
    <ErpStack>
      {notice}
      <section aria-label="Costs" className="flex flex-col gap-1">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Costs</h3>
        {reference && <p className={cn(chromeText.xs, 'text-ink3')}>{`Bill ${reference}`}</p>}
        {detail.costs.length === 0 ? (
          <EmptyState title="No cost lines were recorded" />
        ) : (
          <ul className="divide-y divide-edge" aria-label="Cost lines">
            {detail.costs.map((c, i) => (
              <li key={`${c.type}-${i}`} className="flex items-center gap-2 py-1.5">
                <Chip tone="accent" icon={null}>
                  {costTypeLabel(c.type)}
                </Chip>
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink2')}>
                  {c.description || '—'}
                </span>
                <span className={cn(chromeText.sm, 'erp-num font-medium text-ink')}>
                  {money(c.amount)}
                </span>
              </li>
            ))}
            <li className="flex justify-between py-1.5 font-semibold text-ink">
              <span className={chromeText.sm}>Total</span>
              <span className={cn(chromeText.sm, 'erp-num')}>{money(total)}</span>
            </li>
          </ul>
        )}
      </section>
      <section aria-label="Spread over the receipt" className="flex flex-col gap-1">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Spread over the receipt</h3>
        <AllocationTable detail={detail} money={money} />
      </section>
    </ErpStack>
  );
}

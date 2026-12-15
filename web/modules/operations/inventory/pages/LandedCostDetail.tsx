import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { costTypeLabel, type LandedCostDetail } from '../lib/landedCost';
import { AllocationTable } from './LandedCostSheets';

/** One allocation: its cost lines with their total, and how they were spread over the receipt. */
export function AllocationDetail({
  detail,
  total,
  money,
}: {
  readonly detail: LandedCostDetail;
  readonly total: number;
  readonly money: (n: number) => string;
}) {
  return (
    <ErpStack>
      <section aria-label="Costs" className="flex flex-col gap-1">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Costs</h3>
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

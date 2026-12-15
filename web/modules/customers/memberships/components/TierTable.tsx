import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatCount, formatPercent } from '@erp/kit/format';
import { tierMembersHref, type TierShare } from '../lib/membershipsHub';

const HEAD_CELL = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]';

/**
 * Members per tier as a table: discount, the points that reach it, members and
 * share, with every member in the footer.
 */
export function TierTable({
  rows,
  total,
  list,
}: {
  readonly rows: readonly TierShare[];
  /** Every member, tiered or not. */
  readonly total: number;
  /** The members list path each tier links into. */
  readonly list: string;
}) {
  return (
    <div className="erp-table overflow-x-auto rounded-[var(--radius)] border border-edge">
      <table className={cn(chromeText.sm, 'w-full border-collapse text-ink')}>
        <caption className="sr-only">Members per tier</caption>
        <thead>
          <tr className={cn(chromeText.xs, 'border-b border-edge text-ink3')}>
            <th scope="col" className={cn(HEAD_CELL, 'text-start font-medium')}>
              Tier
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Discount
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Points to reach
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Members
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Share
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((tier) => (
            <tr key={tier.id || 'none'} className="border-b border-edge last:border-b-0">
              <th scope="row" className="min-w-[8rem] text-start font-normal">
                <Link
                  to={tierMembersHref(list, tier.id)}
                  className={cn(focusRing, 'rounded-sm font-medium hover:underline')}
                >
                  {tier.name}
                </Link>
              </th>
              <td className="erp-num text-[var(--eh-ink)]">
                {tier.discount > 0 ? formatPercent(tier.discount) : '—'}
              </td>
              <td className="erp-num text-ink2">
                {tier.id && tier.points > 0 ? formatCount(tier.points) : '—'}
              </td>
              <td className="erp-num font-medium">{formatCount(tier.count)}</td>
              <td className="erp-num text-ink2">{formatPercent(tier.share * 100, 0)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t border-edge font-medium">
            <th scope="row" className="text-start">
              All members
            </th>
            <td />
            <td />
            <td className="erp-num">{formatCount(total)}</td>
            <td className="erp-num text-ink2">{formatPercent(total > 0 ? 100 : 0, 0)}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

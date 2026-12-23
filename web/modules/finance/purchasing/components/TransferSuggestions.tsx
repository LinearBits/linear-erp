import { Link } from 'react-router-dom';
import { ArrowLeftRightIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatQuantity } from '@erp/kit/format';
import { TRANSFER_LINK_LINES } from '@erp/kit/transferDraft';
import { ErpSection } from '@erp/components/PageKit';
import { itemLabel, type TransferGroup } from '../lib/reorder';
import { transferGroupLink } from '../lib/reorderData';
import { PanelLink } from './parts';

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');

/**
 * What one warehouse can send another that is low, before anything is bought.
 * Each pair opens as one new transfer with its items filled in.
 */
export function TransferSuggestions({
  groups,
  warehouses,
  canTransfer,
  canOpenProduct,
}: {
  readonly groups: readonly TransferGroup[];
  readonly warehouses: ReadonlyMap<string, string>;
  readonly canTransfer: boolean;
  readonly canOpenProduct: boolean;
}) {
  const name = (id: string) => warehouses.get(id) || 'Another warehouse';
  return groups.map((group) => {
    const title = `${name(group.from)} to ${name(group.to)}`;
    return (
      <ErpSection
        key={group.key}
        id={`move-${group.key}`}
        remember={false}
        title={`Move from ${title}`}
        icon={ArrowLeftRightIcon}
        count={group.items.length}
        description={
          group.items.length > TRANSFER_LINK_LINES
            ? `A transfer starts with the first ${countOf(TRANSFER_LINK_LINES, 'item')}. Come back for the rest once it ships.`
            : 'Already yours, so there is nothing to buy.'
        }
        actions={
          canTransfer ? (
            <PanelLink to={transferGroupLink(group)}>Start this transfer</PanelLink>
          ) : undefined
        }
      >
        <div className="overflow-x-auto">
          <table className="w-full border-collapse">
            <caption className="sr-only">{`Items to move from ${title}`}</caption>
            <thead>
              <tr className="border-b border-edge bg-panel2">
                <th scope="col" className={cn(HEAD, 'text-start')}>
                  Item
                </th>
                <th scope="col" className={cn(HEAD, 'erp-num')}>
                  {`In ${name(group.to)}`}
                </th>
                <th scope="col" className={cn(HEAD, 'erp-num')}>
                  {`${name(group.from)} can spare`}
                </th>
                <th scope="col" className={cn(HEAD, 'erp-num')}>
                  Move
                </th>
              </tr>
            </thead>
            <tbody>
              {group.items.map((item) => (
                <tr
                  key={`${item.product_id}|${item.product_variant_id ?? ''}`}
                  className="border-b border-edge last:border-b-0"
                >
                  <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                    {canOpenProduct ? (
                      <Link
                        to={erpModulePath('catalog', `products/${item.product_id}`)}
                        className={cn(
                          chromeText.sm,
                          focusRing,
                          'block truncate text-ink hover:underline',
                        )}
                      >
                        {itemLabel(item)}
                      </Link>
                    ) : (
                      <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                        {itemLabel(item)}
                      </span>
                    )}
                    {item.sku && (
                      <span className={cn(chromeText.xs, 'block font-mono text-ink3')}>
                        {item.sku}
                      </span>
                    )}
                  </th>
                  <td className={cn(CELL, 'erp-num')}>
                    <Chip tone={item.on_hand <= 0 ? 'bad' : 'warn'} icon={null} mono>
                      {formatQuantity(item.on_hand)}
                    </Chip>
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {`reorder at ${formatQuantity(item.threshold)}`}
                    </span>
                  </td>
                  <td className={cn(chromeText.sm, CELL, 'erp-num text-ink3')}>
                    {formatQuantity(item.spare)}
                  </td>
                  <td className={cn(chromeText.sm, CELL, 'erp-num font-medium text-ink')}>
                    {formatQuantity(item.quantity)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ErpSection>
    );
  });
}

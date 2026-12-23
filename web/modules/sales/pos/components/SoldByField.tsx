import { UserCheckIcon } from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { fetchSalespeople } from '../lib/salespeople';

/**
 * Who sold the order, on a till that asks (Settings → POS). Left alone it is the
 * cashier, who then earns the commission; the choice goes back to them with the
 * next order.
 */
export function SoldByField({
  cashierId,
  cashierName,
  value,
  onChange,
}: {
  readonly cashierId: string;
  readonly cashierName: string;
  readonly value: string;
  readonly onChange: (employeeId: string) => void;
}) {
  const people = useErpResource('pos:salespeople', fetchSalespeople);
  const others = (people.data ?? []).filter((person) => person.id !== cashierId);
  const unlisted = value !== '' && !others.some((person) => person.id === value);
  return (
    <div className="flex flex-col gap-1">
      <label className="flex min-h-10 items-center gap-2 pointer-coarse:min-h-11">
        <UserCheckIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
        <span className={cn(chromeText.sm, 'shrink-0 text-ink2')}>Sold by</span>
        <select
          className={cn(INPUT_CLS, 'erp-select min-w-0 flex-1')}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        >
          <option value="">{cashierName ? `${cashierName} (cashier)` : 'The cashier'}</option>
          {unlisted && <option value={value}>The person chosen before</option>}
          {others.map((person) => (
            <option key={person.id} value={person.id}>
              {person.name}
            </option>
          ))}
        </select>
      </label>
      {people.error && !people.data && (
        <p role="status" className={cn(chromeText.xs, 'm-0 text-ink3')}>
          Could not load the staff. The sale counts for the cashier.
        </p>
      )}
    </div>
  );
}

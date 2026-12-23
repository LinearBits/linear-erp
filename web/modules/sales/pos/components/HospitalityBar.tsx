import { ChefHatIcon, SplitIcon, UtensilsCrossedIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { Segments } from '@erp/components/Segments';
import { ORDER_TYPES, type OrderType } from '../lib/tableService';
import { KITCHEN_STATIONS, type KitchenStation, type useKitchenOrder } from './useKitchenOrder';

/** The table, order type, kitchen station, and check actions above a hospitality till's cart. */
export function HospitalityBar({
  kitchen,
  hasLines,
  onPickTable,
  onSplitCheck,
}: {
  readonly kitchen: ReturnType<typeof useKitchenOrder>;
  readonly hasLines: boolean;
  readonly onPickTable: () => void;
  readonly onSplitCheck: () => void;
}) {
  const { table, orderType, station, firing, pending } = kitchen;
  const allFired = hasLines && pending.length === 0;
  return (
    <div
      role="group"
      aria-label="Table and kitchen"
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-edge bg-panel px-3 py-2"
    >
      <div className="flex flex-wrap items-center gap-2">
        <Btn
          size="sm"
          variant={table ? 'primary' : 'ghost'}
          icon={<UtensilsCrossedIcon className="size-3.5" />}
          onClick={onPickTable}
        >
          {table ? `${table.label} · ${table.guestCount}p` : 'Select table'}
        </Btn>
        {orderType && (
          <Segments<OrderType>
            label="Order type"
            value={orderType}
            onChange={kitchen.setOrderType}
            options={ORDER_TYPES}
          />
        )}
        <select
          aria-label="Kitchen station"
          value={station}
          onChange={(e) => kitchen.setStation(e.target.value as KitchenStation)}
          className="h-8 rounded-md border border-edge bg-canvas px-2 text-xs text-ink"
        >
          {KITCHEN_STATIONS.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        <Btn
          size="sm"
          variant="primary"
          icon={<ChefHatIcon className="size-3.5" />}
          disabled={!hasLines || allFired || firing}
          loading={firing}
          onClick={() => void kitchen.fire()}
        >
          {allFired ? 'Fired to kitchen' : 'Fire to kitchen'}
        </Btn>
        <Btn
          size="sm"
          variant="ghost"
          icon={<SplitIcon className="size-3.5" />}
          disabled={!hasLines}
          onClick={onSplitCheck}
        >
          Split check
        </Btn>
      </div>
      <ButtonLink size="sm" variant="quiet" to={erpModulePath('pos', 'kds')}>
        Kitchen display
      </ButtonLink>
    </div>
  );
}

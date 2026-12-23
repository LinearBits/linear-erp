import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import type { DeliverableLine } from '../lib/deliveries';
import { ShipLineUnits, type ShipUnits } from './ShipUnits';

/** What each order line sends: its quantity, what the warehouse has of it, and its units. */
export function DeliverLines({
  lines,
  quantities,
  errors,
  inStock,
  ship,
  attempted,
  onChange,
}: {
  readonly lines: readonly DeliverableLine[];
  readonly quantities: Readonly<Record<number, string>>;
  readonly errors: Readonly<Record<number, string>>;
  /** In the chosen warehouse, by order line; null while it loads. */
  readonly inStock: ReadonlyMap<number, number> | null;
  readonly ship: ShipUnits;
  readonly attempted: boolean;
  readonly onChange: (index: number, value: string) => void;
}) {
  return (
    <ul aria-label="Goods to deliver" className="m-0 flex list-none flex-col gap-2 p-0">
      {lines.map((line) => {
        const asked = Number((quantities[line.index] ?? '').trim()) || 0;
        const here = inStock?.get(line.index);
        const short = line.stocked && here !== undefined && asked > here;
        return (
          <li key={line.index} className="rounded-[var(--radius)] border border-edge p-2.5">
            <div className="flex items-baseline justify-between gap-2">
              <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{line.name}</p>
              {line.stocked && (
                <p
                  className={cn(
                    chromeText.xs,
                    'shrink-0 tabular-nums',
                    short ? 'font-medium text-warn' : 'text-ink2',
                  )}
                >
                  {here === undefined
                    ? 'Checking stock'
                    : `${formatQuantity(Math.max(here, 0))} in stock`}
                </p>
              )}
            </div>
            <Field
              dense
              label="Quantity"
              hint={`Up to ${formatQuantity(line.open)}${line.unit ? ` ${line.unit}` : ''}`}
              error={attempted ? errors[line.index] : undefined}
            >
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                aria-label={`Quantity to deliver, ${line.name}`}
                value={quantities[line.index] ?? ''}
                onChange={(e) => onChange(line.index, e.target.value)}
              />
            </Field>
            <ShipLineUnits ship={ship} index={line.index} attempted={attempted} />
          </li>
        );
      })}
    </ul>
  );
}

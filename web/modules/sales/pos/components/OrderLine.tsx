import { useEffect, useRef, type ReactNode } from 'react';
import {
  BarcodeIcon,
  ChefHatIcon,
  MinusIcon,
  PercentIcon,
  PlusIcon,
  ScaleIcon,
  StickyNoteIcon,
  Trash2Icon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import { discountBadge, type CartLine } from '../lib/cart';
import { lineQuantityLabel, measuredUnit } from '../lib/measured';

/** Which part of the line sheet a button on the line opens. */
export type LineEdit = 'discount' | 'note';

function LineButton({
  label,
  text,
  icon,
  onClick,
  className,
}: {
  /** Accessible name; the visible text when there is any starts it. */
  readonly label: string;
  readonly text?: string | undefined;
  readonly icon: ReactNode;
  readonly onClick: () => void;
  readonly className?: string | undefined;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-label={label}
      title={text ? undefined : label}
      onMouseDown={(event) => event.preventDefault()}
      onClick={onClick}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex min-h-9 min-w-10 touch-manipulation items-center justify-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-2.5 font-medium text-ink transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] hover:border-[var(--eh-line)] hover:bg-panel2 active:scale-[0.97] pointer-coarse:min-h-11 pointer-coarse:min-w-11 motion-reduce:transition-none',
        className,
      )}
    >
      {icon}
      {text}
    </button>
  );
}

/**
 * One line of the order. Tapping it selects it: the number pad then acts on
 * it, and its own buttons open under it.
 */
export function OrderLine({
  line,
  unitPrice,
  amount,
  inStock,
  selected,
  typing,
  hospitality,
  money,
  onSelect,
  onQuantity,
  onRemove,
  onMeasure,
  onEdit,
  onModifiers,
  tracking,
}: {
  readonly line: CartLine;
  readonly unitPrice: number | undefined;
  readonly amount: { readonly gross: number; readonly lineDiscount: number } | undefined;
  readonly inStock: number | undefined;
  readonly selected: boolean;
  /** A half-typed quantity the line cannot take yet ("0."). */
  readonly typing: string | null;
  readonly hospitality: boolean;
  readonly money: (n: number) => string;
  readonly onSelect: () => void;
  readonly onQuantity: (quantity: number) => void;
  readonly onRemove: () => void;
  readonly onMeasure?: (() => void) | undefined;
  readonly onEdit: (what: LineEdit) => void;
  readonly onModifiers?: (() => void) | undefined;
  /** The serial numbers or batches a tracked line takes, and what is still wrong with them. */
  readonly tracking?:
    | { readonly text: string; readonly problem: string | null; readonly onChoose: () => void }
    | undefined;
}) {
  const row = useRef<HTMLLIElement>(null);
  const unit = measuredUnit(line.unit);
  const quantity = typing ?? lineQuantityLabel(line);
  const badge = discountBadge(line.discount, money);
  const notes = line.kitchenNotes || line.note;
  useEffect(() => {
    if (selected) row.current?.scrollIntoView?.({ block: 'nearest' });
  }, [selected, line.quantity]);
  return (
    <li ref={row} className={cn('border-b border-edge/70', selected && 'bg-[var(--eh-soft)]')}>
      <button
        tabIndex={0}
        type="button"
        aria-pressed={selected}
        onMouseDown={(event) => event.preventDefault()}
        onClick={onSelect}
        className={cn(
          focusRing,
          'flex min-h-12 w-full touch-manipulation items-start gap-2.5 px-3 py-2.5 text-start transition-colors hover:bg-panel2/40 focus-visible:ring-inset focus-visible:ring-offset-0 motion-reduce:transition-none',
          selected &&
            'shadow-[inset_3px_0_var(--accent)] hover:bg-transparent rtl:shadow-[inset_-3px_0_var(--accent)]',
        )}
      >
        <span
          className={cn(
            chromeText.sm,
            'min-w-9 shrink-0 rounded-[calc(var(--radius)-2px)] border px-1.5 py-0.5 text-center leading-tight font-semibold tabular-nums',
            selected
              ? 'border-[var(--eh-line)] bg-panel text-[var(--eh-ink)]'
              : 'border-edge bg-panel/60 text-ink2',
          )}
        >
          {quantity}
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'line-clamp-2 font-medium text-ink')}>
            <bdi dir="auto">{line.name}</bdi>
          </span>
          <span className={cn(chromeText.xs, 'mt-0.5 flex flex-wrap items-center gap-x-1.5 text-ink3')}>
            {unitPrice === undefined
              ? 'Pricing…'
              : unit
                ? `${money(unitPrice)}/${unit.id}`
                : `${money(unitPrice)} each`}
            {badge && (
              <span className="rounded bg-panel2 px-1 font-medium text-[var(--eh-ink)]">
                {badge}
              </span>
            )}
            {inStock !== undefined && line.quantity > inStock && (
              <span className="font-medium text-warn">
                {inStock > 0
                  ? `Only ${formatQuantity(inStock)}${unit ? ` ${unit.id}` : ''} in stock`
                  : 'Out of stock'}
              </span>
            )}
            {line.course && (
              <span className="rounded bg-well px-1 uppercase text-ink2">
                {line.course}
                {line.seatNumber ? ` · S${line.seatNumber}` : ''}
              </span>
            )}
            {line.modifiers && line.modifiers.length > 0 && (
              <span className="truncate text-[var(--eh-ink)]">
                + {line.modifiers.map((m) => m.name).join(', ')}
              </span>
            )}
            {tracking?.text && <span className="min-w-0 break-words">{tracking.text}</span>}
            {tracking?.problem && <span className="font-medium text-warn">{tracking.problem}</span>}
            {notes && (
              <span className="truncate italic">
                <bdi dir="auto">{notes}</bdi>
              </span>
            )}
          </span>
        </span>
        <span className={cn(chromeText.sm, 'erp-num shrink-0 font-semibold text-ink')}>
          {!amount ? (
            '…'
          ) : amount.lineDiscount > 0 ? (
            <>
              <s className="block font-normal text-ink3">{money(amount.gross)}</s>
              {money(amount.gross - amount.lineDiscount)}
            </>
          ) : (
            money(amount.gross)
          )}
        </span>
      </button>
      {selected && (
        <div
          role="group"
          aria-label={`Change ${line.name}`}
          className="flex flex-wrap gap-1.5 px-3 pb-2.5"
        >
          {unit
            ? onMeasure && (
                <LineButton
                  label={`Amount of ${line.name}`}
                  text="Amount"
                  icon={<ScaleIcon aria-hidden="true" className="size-3.5" />}
                  onClick={onMeasure}
                />
              )
            : !line.appointmentId && (
                <>
                  <LineButton
                    label={`One less ${line.name}`}
                    icon={<MinusIcon aria-hidden="true" className="size-4" />}
                    onClick={() => (line.quantity > 1 ? onQuantity(line.quantity - 1) : onRemove())}
                  />
                  <LineButton
                    label={`One more ${line.name}`}
                    icon={<PlusIcon aria-hidden="true" className="size-4" />}
                    onClick={() => onQuantity(line.quantity + 1)}
                  />
                </>
              )}
          {tracking && (
            <LineButton
              label={`${line.tracks === 'serial' ? 'Serial numbers' : 'Batches'} of ${line.name}`}
              text={line.tracks === 'serial' ? 'Serials' : 'Batches'}
              icon={<BarcodeIcon aria-hidden="true" className="size-3.5" />}
              onClick={tracking.onChoose}
            />
          )}
          <LineButton
            label={`Discount on ${line.name}`}
            text="Discount"
            icon={<PercentIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => onEdit('discount')}
          />
          <LineButton
            label={`Note on ${line.name}`}
            text="Note"
            icon={<StickyNoteIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => onEdit('note')}
          />
          {hospitality && onModifiers && (
            <LineButton
              label={`Modifiers for ${line.name}`}
              icon={<ChefHatIcon aria-hidden="true" className="size-4" />}
              onClick={onModifiers}
            />
          )}
          <LineButton
            label={`Remove ${line.name}`}
            icon={<Trash2Icon aria-hidden="true" className="size-4" />}
            className="ms-auto text-bad hover:border-bad/40 hover:bg-badbg/40"
            onClick={onRemove}
          />
        </div>
      )}
    </li>
  );
}

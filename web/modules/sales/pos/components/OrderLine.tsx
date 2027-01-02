import { useEffect, useRef, type ReactNode } from 'react';
import {
  BarcodeIcon,
  ChefHatIcon,
  CopyPlusIcon,
  LayersIcon,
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
  readonly label: string;
  readonly text?: string | undefined;
  readonly icon?: ReactNode;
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
        'inline-flex h-7 min-w-7 touch-manipulation items-center justify-center gap-1 rounded-[calc(var(--radius)-2px)] border border-edge bg-panel px-2 font-medium text-ink transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] hover:border-[var(--eh-line)] hover:bg-panel2 active:scale-[0.97] pointer-coarse:min-h-10 pointer-coarse:min-w-10 motion-reduce:transition-none',
        className,
      )}
    >
      {icon}
      {text}
    </button>
  );
}

/**
 * Compact precision order line. Tapping selects it and reveals a single-row
 * inline quick-edit strip: -/+, quick qty chips (×2/×3/×5), swap variant,
 * duplicate line, discount, note, modifiers, and remove.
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
  onDuplicate,
  onSwapVariant,
  onModifiers,
  tracking,
}: {
  readonly line: CartLine;
  readonly unitPrice: number | undefined;
  readonly amount: { readonly gross: number; readonly lineDiscount: number } | undefined;
  readonly inStock: number | undefined;
  readonly selected: boolean;
  readonly typing: string | null;
  readonly hospitality: boolean;
  readonly money: (n: number) => string;
  readonly onSelect: () => void;
  readonly onQuantity: (quantity: number) => void;
  readonly onRemove: () => void;
  readonly onMeasure?: (() => void) | undefined;
  readonly onEdit: (what: LineEdit) => void;
  readonly onDuplicate?: (() => void) | undefined;
  readonly onSwapVariant?: (() => void) | undefined;
  readonly onModifiers?: (() => void) | undefined;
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
    <li ref={row} className={cn('border-b border-edge/60', selected && 'bg-[var(--eh-soft)]/70')}>
      <button
        tabIndex={0}
        type="button"
        aria-pressed={selected}
        onMouseDown={(event) => event.preventDefault()}
        onClick={onSelect}
        className={cn(
          focusRing,
          'flex min-h-10 w-full touch-manipulation items-start gap-2 px-2.5 py-1.5 text-start transition-colors hover:bg-panel2/40 focus-visible:ring-inset focus-visible:ring-offset-0 motion-reduce:transition-none',
          selected &&
            'shadow-[inset_3px_0_var(--accent)] hover:bg-transparent rtl:shadow-[inset_-3px_0_var(--accent)]',
        )}
      >
        <span
          className={cn(
            chromeText.xs,
            'min-w-8 shrink-0 rounded-[calc(var(--radius)-2px)] border px-1 py-0.5 text-center leading-tight font-semibold tabular-nums',
            selected
              ? 'border-[var(--eh-line)] bg-panel text-[var(--eh-ink)]'
              : 'border-edge bg-panel/60 text-ink2',
          )}
        >
          {quantity}
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'line-clamp-1 font-medium text-ink')}>
            <bdi dir="auto">{line.name}</bdi>
          </span>
          <span className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-1.5 text-ink3')}>
            {unitPrice === undefined
              ? 'Pricing…'
              : unit
                ? `${money(unitPrice)}/${unit.id}`
                : `${money(unitPrice)} each`}
            {line.isCustom && (
              <span className="rounded bg-panel2 px-1 font-medium text-ink2">
                {line.taxable === false ? 'Custom · Tax-free' : 'Custom'}
              </span>
            )}
            {badge && (
              <span className="pos-money--discount rounded bg-warnbg/70 px-1.5 font-semibold">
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
        <span className={cn(chromeText.sm, 'pos-money--price erp-num shrink-0 font-bold')}>
          {!amount ? (
            '…'
          ) : amount.lineDiscount > 0 ? (
            <>
              <s className="block text-xs font-normal text-ink3">{money(amount.gross)}</s>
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
          className="flex flex-wrap items-center gap-1 px-2.5 pb-2"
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
                    icon={<MinusIcon aria-hidden="true" className="size-3.5" />}
                    onClick={() => (line.quantity > 1 ? onQuantity(line.quantity - 1) : onRemove())}
                  />
                  <LineButton
                    label={`One more ${line.name}`}
                    icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
                    onClick={() => onQuantity(line.quantity + 1)}
                  />
                  {!line.tracks &&
                    ([2, 3, 5] as const).map((preset) => (
                      <LineButton
                        key={preset}
                        label={`Set quantity of ${line.name} to ${preset}`}
                        text={`×${preset}`}
                        className={cn(
                          'tabular-nums',
                          line.quantity === preset &&
                            'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]',
                        )}
                        onClick={() => onQuantity(preset)}
                      />
                    ))}
                </>
              )}
          {line.variantId && onSwapVariant && (
            <LineButton
              label={`Swap variant for ${line.name}`}
              text="Variant"
              icon={<LayersIcon aria-hidden="true" className="size-3.5" />}
              onClick={onSwapVariant}
            />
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
          {onDuplicate && !line.appointmentId && line.tracks !== 'serial' && (
            <LineButton
              label={`Duplicate ${line.name}`}
              icon={<CopyPlusIcon aria-hidden="true" className="size-3.5" />}
              onClick={onDuplicate}
            />
          )}
          {hospitality && onModifiers && (
            <LineButton
              label={`Modifiers for ${line.name}`}
              icon={<ChefHatIcon aria-hidden="true" className="size-3.5" />}
              onClick={onModifiers}
            />
          )}
          <LineButton
            label={`Remove ${line.name}`}
            icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
            className="ms-auto text-bad hover:border-bad/40 hover:bg-badbg/40"
            onClick={onRemove}
          />
        </div>
      )}
    </li>
  );
}

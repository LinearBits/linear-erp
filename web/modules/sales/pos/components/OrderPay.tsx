import { BanknoteIcon, CreditCardIcon, WalletCardsIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { PadKey } from '../lib/keypad';
import { NumberPad } from './NumberPad';

/** How the order is paid when a button says so; undefined opens every way to pay. */
export type PayWith = 'cash' | 'card';

function PayButton({
  label,
  detail,
  detailDimmed,
  icon,
  primary,
  disabled,
  busy,
  shortcut,
  onClick,
}: {
  readonly label: string;
  readonly detail?: string | undefined;
  readonly detailDimmed: boolean;
  readonly icon: ReactNode;
  readonly primary: boolean;
  readonly disabled: boolean;
  readonly busy: boolean;
  readonly shortcut?: string | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      disabled={disabled}
      aria-busy={busy || undefined}
      aria-keyshortcuts={shortcut}
      title={shortcut ? `${label} (${shortcut})` : undefined}
      onMouseDown={(event) => event.preventDefault()}
      onClick={onClick}
      className={cn(
        focusRing,
        'flex min-h-11 min-w-0 touch-manipulation flex-col items-center justify-center gap-0.5 rounded-[var(--radius)] border px-2.5 py-1.5 transition-[background-color,border-color,color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:active:scale-[0.98] motion-reduce:transition-none',
        primary
          ? 'border-brand-500/80 bg-primary-solid text-primary-solid-foreground enabled:hover:bg-primary-solid-hover disabled:border-edge disabled:bg-panel2 disabled:text-ink3 disabled:opacity-75'
          : 'border-border-control bg-control text-ink enabled:hover:border-[var(--eh-line)] enabled:hover:bg-surface-200 disabled:border-edge disabled:bg-panel/60 disabled:text-ink3 disabled:opacity-65',
      )}
    >
      <span className={cn(chromeText.title, 'inline-flex max-w-full items-center gap-2')}>
        {icon}
        <span className="truncate">{label}</span>
      </span>
      {detail && (
        <span
          className={cn(
            chromeText.sm,
            'max-w-full truncate font-medium tabular-nums',
            detailDimmed && 'opacity-60',
          )}
        >
          {detail}
        </span>
      )}
    </button>
  );
}

/** The foot of the order: the number pad for the selected line and the ways to pay. */
export function OrderPay({
  total,
  empty = false,
  updating = false,
  settled,
  accepted,
  disabled,
  waiting,
  keypad,
  onPay,
}: {
  /** What is to pay, formatted; empty while it is worked out. */
  readonly total: string;
  readonly empty?: boolean;
  /** `total` is an estimate while the server prices the order; payment waits for the answer. */
  readonly updating?: boolean;
  /** How the order is already paid in full, e.g. "Paid online": one button completes it. */
  readonly settled?: string | undefined;
  readonly accepted: { readonly cash: boolean; readonly card: boolean };
  readonly disabled: boolean;
  /** Payment was asked for and opens once the prices are in. */
  readonly waiting: boolean;
  /** The number pad; null when the cashier hides it. */
  readonly keypad: {
    readonly line: string;
    readonly enabled: boolean;
    readonly decimals: boolean;
    readonly press: (key: PadKey) => void;
  } | null;
  readonly onPay: (method?: PayWith) => void;
}) {
  const quick = accepted.cash || accepted.card;
  const shared = { disabled, busy: waiting, detailDimmed: updating };
  const buttons = settled ? (
    <PayButton
      {...shared}
      label="Complete"
      detail={settled}
      icon={<WalletCardsIcon aria-hidden="true" className="size-4 shrink-0 max-xl:hidden" />}
      primary
      shortcut="F9"
      onClick={() => onPay()}
    />
  ) : (
    <>
      {accepted.cash && (
        <PayButton
          {...shared}
          label="Cash"
          detail={total}
          icon={<BanknoteIcon aria-hidden="true" className="size-4 shrink-0" />}
          primary
          shortcut="F9"
          onClick={() => onPay('cash')}
        />
      )}
      {accepted.card && (
        <PayButton
          {...shared}
          label="Card"
          detail={accepted.cash ? undefined : total}
          icon={<CreditCardIcon aria-hidden="true" className="size-4 shrink-0" />}
          primary={!accepted.cash}
          shortcut={accepted.cash ? undefined : 'F9'}
          onClick={() => onPay('card')}
        />
      )}
      <PayButton
        {...shared}
        label={quick ? 'Split or other' : 'Take payment'}
        icon={<WalletCardsIcon aria-hidden="true" className="size-4 shrink-0 max-xl:hidden" />}
        primary={!quick}
        onClick={() => onPay()}
      />
    </>
  );
  if (!keypad) {
    return <div className="grid auto-cols-fr grid-flow-col gap-1.5">{buttons}</div>;
  }
  return (
    <div className="flex flex-col gap-1.5">
      <p className={cn(chromeText.xs, 'pos-order__pad-label m-0 truncate text-ink3')}>
        {keypad.enabled && keypad.line ? (
          <>
            Quantity for <bdi dir="auto">{keypad.line}</bdi>
          </>
        ) : empty ? (
          'Quantity pad'
        ) : (
          'Select a line to change quantity'
        )}
      </p>
      <NumberPad
        label={keypad.line ? `Quantity of ${keypad.line}` : 'Quantity'}
        disabled={!keypad.enabled}
        decimals={keypad.decimals}
        onKey={keypad.press}
        className="pos-order__pad"
      >
        <div
          className={cn(
            'pos-order__pay grid gap-1.5',
            settled
              ? 'grid-rows-1'
              : accepted.cash && accepted.card
                ? 'grid-rows-[2fr_1fr_1fr]'
                : 'grid-rows-[2fr_1fr]',
          )}
        >
          {buttons}
        </div>
      </NumberPad>
    </div>
  );
}

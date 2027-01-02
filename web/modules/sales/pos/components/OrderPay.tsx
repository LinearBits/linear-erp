import {
  BanknoteIcon,
  CalculatorIcon,
  CreditCardIcon,
  WalletCardsIcon,
  ZapIcon,
} from 'lucide-react';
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
  accent,
  disabled,
  busy,
  shortcut,
  title,
  onClick,
}: {
  readonly label: string;
  readonly detail?: string | undefined;
  readonly detailDimmed: boolean;
  readonly icon: ReactNode;
  readonly primary: boolean;
  readonly accent?: boolean | undefined;
  readonly disabled: boolean;
  readonly busy: boolean;
  readonly shortcut?: string | undefined;
  readonly title?: string | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      disabled={disabled}
      aria-busy={busy || undefined}
      aria-keyshortcuts={shortcut}
      title={title ?? (shortcut ? `${label} (${shortcut})` : undefined)}
      onMouseDown={(event) => event.preventDefault()}
      onClick={onClick}
      className={cn(
        focusRing,
        'flex min-h-10 min-w-0 touch-manipulation flex-col items-center justify-center gap-0.5 rounded-[var(--radius)] border px-2 py-1.5 transition-[background-color,border-color,color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:active:scale-[0.98] pointer-coarse:min-h-12 motion-reduce:transition-none',
        primary
          ? 'border-brand-500/80 bg-primary-solid text-primary-solid-foreground enabled:hover:bg-primary-solid-hover disabled:border-edge disabled:bg-panel2 disabled:text-ink3 disabled:opacity-75'
          : accent
            ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)] enabled:hover:bg-[var(--eh-soft-2)] disabled:border-edge disabled:bg-panel/60 disabled:text-ink3 disabled:opacity-65'
            : 'border-border-control bg-control text-ink enabled:hover:border-[var(--eh-line)] enabled:hover:bg-surface-200 disabled:border-edge disabled:bg-panel/60 disabled:text-ink3 disabled:opacity-65',
      )}
    >
      <span
        className={cn(chromeText.sm, 'inline-flex max-w-full items-center gap-1.5 font-semibold')}
      >
        {icon}
        <span className="truncate">{label}</span>
      </span>
      {detail && (
        <span
          className={cn(
            chromeText.xs,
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

/**
 * The foot of the order: compact pay actions (including 1-tap Fast Exact Cash
 * when eligible), optional collapsible number pad, and 1-click keypad toggle.
 */
export function OrderPay({
  total,
  empty = false,
  updating = false,
  settled,
  accepted,
  disabled,
  waiting,
  fastCashEligible = false,
  fastCashBusy = false,
  onFastCash,
  keypad,
  onToggleKeypad,
  onPay,
}: {
  readonly total: string;
  readonly empty?: boolean;
  readonly updating?: boolean;
  readonly settled?: string | undefined;
  readonly accepted: { readonly cash: boolean; readonly card: boolean };
  readonly disabled: boolean;
  readonly waiting: boolean;
  readonly fastCashEligible?: boolean | undefined;
  readonly fastCashBusy?: boolean | undefined;
  readonly onFastCash?: (() => void) | undefined;
  readonly keypad: {
    readonly line: string;
    readonly enabled: boolean;
    readonly decimals: boolean;
    readonly press: (key: PadKey) => void;
  } | null;
  readonly onToggleKeypad?: (() => void) | undefined;
  readonly onPay: (method?: PayWith) => void;
}) {
  const quick = accepted.cash || accepted.card;
  const shared = { disabled: disabled || fastCashBusy, busy: waiting, detailDimmed: updating };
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

  const fastCashStrip =
    !settled && accepted.cash && onFastCash && fastCashEligible && total && !empty ? (
      <div className="flex items-center gap-1.5">
        <button
          tabIndex={disabled || fastCashBusy || updating ? -1 : 0}
          type="button"
          disabled={disabled || fastCashBusy || updating}
          onClick={onFastCash}
          title="Instant 1-tap exact cash checkout (no change due)"
          className={cn(
            chromeText.xs,
            focusRing,
            'flex h-8 min-w-0 flex-1 items-center justify-center gap-1.5 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2.5 font-semibold text-[var(--eh-ink)] transition-[color,background-color,transform] duration-150 hover:bg-[var(--eh-soft-2)] active:scale-[0.98] disabled:opacity-50',
          )}
        >
          <ZapIcon aria-hidden="true" className="size-3.5 shrink-0" />
          <span className="truncate">
            {fastCashBusy ? 'Completing exact cash…' : `Exact Cash · ${total}`}
          </span>
        </button>
        {onToggleKeypad && (
          <button
            tabIndex={0}
            type="button"
            aria-pressed={keypad !== null}
            aria-label={keypad ? 'Hide number pad' : 'Show number pad'}
            title={keypad ? 'Hide number pad' : 'Show number pad'}
            onClick={onToggleKeypad}
            className={cn(
              focusRing,
              'grid size-8 shrink-0 place-items-center rounded-[var(--radius)] border transition-colors',
              keypad
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-edge bg-panel text-ink3 hover:border-[var(--eh-line)] hover:text-ink',
            )}
          >
            <CalculatorIcon className="size-3.5" aria-hidden="true" />
          </button>
        )}
      </div>
    ) : onToggleKeypad ? (
      <div className="flex justify-end">
        <button
          tabIndex={0}
          type="button"
          aria-pressed={keypad !== null}
          onClick={onToggleKeypad}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex h-7 items-center gap-1 rounded border px-2 font-medium transition-colors',
            keypad
              ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
              : 'border-edge bg-panel text-ink3 hover:border-[var(--eh-line)] hover:text-ink',
          )}
        >
          <CalculatorIcon className="size-3" aria-hidden="true" />
          {keypad ? 'Hide pad' : 'Keypad'}
        </button>
      </div>
    ) : null;

  if (!keypad) {
    return (
      <div className="flex flex-col gap-1.5">
        {fastCashStrip}
        <div className="grid auto-cols-fr grid-flow-col gap-1.5">{buttons}</div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <p className={cn(chromeText.xs, 'pos-order__pad-label m-0 truncate text-ink3')}>
          {keypad.enabled && keypad.line ? (
            <>
              Quantity for <bdi dir="auto">{keypad.line}</bdi>
            </>
          ) : empty ? (
            'Quantity pad'
          ) : (
            'Select a line to type quantity'
          )}
        </p>
        {onToggleKeypad && (
          <button
            tabIndex={0}
            type="button"
            onClick={onToggleKeypad}
            className={cn(chromeText.xs, focusRing, 'rounded px-1.5 text-ink3 hover:text-ink')}
          >
            Hide pad
          </button>
        )}
      </div>
      {fastCashStrip && !onToggleKeypad ? fastCashStrip : null}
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

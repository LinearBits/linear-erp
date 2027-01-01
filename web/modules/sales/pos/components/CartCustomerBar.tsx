import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  ChevronDownIcon,
  ShieldCheckIcon,
  SparklesIcon,
  UserIcon,
  UserPlusIcon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { RefPicker } from '@erp/components/RefPicker';
import type { TaxExemptOverride } from '../lib/cart';
import { POINTS_NOT_REDEEMABLE, pointsRedeemable } from '../lib/tender';
import type { TillLoyalty } from './PaymentSheet';

/**
 * Compact 1-line customer strip at the top of the cart pane: walk-in picker,
 * 1-click Customer 360 profile trigger, quick-create customer, loyalty/credit
 * chips, active tax-exempt override pill, and exchange credit strip.
 */
export function CartCustomerBar({
  customerId,
  customerName,
  exempt,
  taxExemptOverride,
  loyalty,
  storeCreditBalance = 0,
  exchangeCredit,
  soldBy,
  money,
  onCustomer,
  onNewCustomer,
  onInspectCustomer,
  onClearTaxExempt,
  onClearExchange,
}: {
  readonly customerId: string;
  readonly customerName?: string | undefined;
  readonly exempt: boolean;
  readonly taxExemptOverride?: TaxExemptOverride | null | undefined;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance?: number | undefined;
  readonly exchangeCredit?: { readonly amount: number; readonly returnNumber: string } | null | undefined;
  readonly soldBy?: ReactNode;
  readonly money: (n: number) => string;
  readonly onCustomer: (id: string) => void;
  readonly onNewCustomer: () => void;
  readonly onInspectCustomer?: (() => void) | undefined;
  readonly onClearTaxExempt?: (() => void) | undefined;
  readonly onClearExchange?: (() => void) | undefined;
}) {
  const [customerOpen, setCustomerOpen] = useState(false);
  const customerInput = useRef<HTMLInputElement>(null);
  const customerTrigger = useRef<HTMLButtonElement>(null);
  const focusAfterToggle = useRef(false);

  useEffect(() => {
    if (!focusAfterToggle.current) return;
    focusAfterToggle.current = false;
    const control = customerOpen ? customerInput.current : customerTrigger.current;
    control?.focus();
  }, [customerOpen]);

  const toggleCustomerPicker = () => {
    focusAfterToggle.current = true;
    setCustomerOpen((open) => !open);
  };

  return (
    <div className="flex shrink-0 flex-col gap-1.5 border-b border-edge px-2.5 py-2">
      {customerOpen || Boolean(customerId) ? (
        <div className="flex items-center gap-1.5">
          {customerId && !customerOpen && onInspectCustomer ? (
            <button
              type="button"
              onClick={onInspectCustomer}
              title="Open Customer 360 profile & order history (F2)"
              className={cn(
                chromeText.sm,
                focusRing,
                'inline-flex h-8 min-w-0 flex-1 items-center gap-1.5 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)]/70 px-2.5 text-start font-medium text-ink transition-colors hover:bg-[var(--eh-soft)]',
              )}
            >
              <UserIcon aria-hidden="true" className="size-3.5 shrink-0 text-[var(--eh-ink)]" />
              <span className="truncate">{customerName || 'Customer'}</span>
              <span className={cn(chromeText.xs, 'ms-auto shrink-0 text-[var(--eh-ink)]')}>
                Profile
              </span>
            </button>
          ) : (
            <Field label="Customer" dense className="min-w-0 flex-1">
              <RefPicker
                entity="Customer"
                name="customer_id"
                value={customerId}
                allowCreate={false}
                onChange={(id) => {
                  onCustomer(id);
                  if (id) setCustomerOpen(false);
                }}
                inputRef={customerInput}
                placeholder="Walk-in customer"
              />
            </Field>
          )}
          {customerId && !customerOpen && (
            <Btn
              size="xs"
              variant="ghost"
              className="h-8 shrink-0"
              onClick={() => setCustomerOpen(true)}
            >
              Change
            </Btn>
          )}
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 border border-edge bg-panel px-2 hover:border-[var(--eh-line)]"
            icon={<UserPlusIcon className="size-3.5" />}
            title="Create a new customer"
            aria-label="New customer"
            onClick={onNewCustomer}
          >
            New
          </Btn>
          {(customerOpen || customerId) && (
            <button
              type="button"
              tabIndex={0}
              onClick={() => {
                if (customerOpen && !customerId) toggleCustomerPicker();
                else if (customerOpen) setCustomerOpen(false);
                else onCustomer('');
              }}
              aria-label={customerOpen && !customerId ? 'Collapse customer picker' : 'Clear customer'}
              className={cn(
                focusRing,
                'grid size-8 shrink-0 place-items-center rounded border border-edge text-ink3 hover:border-[var(--eh-line)] hover:bg-panel2 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          )}
        </div>
      ) : (
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            tabIndex={0}
            ref={customerTrigger}
            onClick={toggleCustomerPicker}
            aria-expanded={false}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex h-8 min-w-0 flex-1 items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel px-2.5 text-start font-medium text-ink transition-[color,background-color,border-color,transform] duration-150 hover:border-[var(--eh-line)] hover:bg-panel2 active:scale-[0.99] motion-reduce:transition-none',
            )}
          >
            <UserIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
            <span className="truncate">Walk-in customer</span>
            <ChevronDownIcon aria-hidden="true" className="ms-auto size-3.5 shrink-0 text-ink3" />
          </button>
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 border border-edge bg-panel px-2 hover:border-[var(--eh-line)]"
            icon={<UserPlusIcon className="size-3.5" />}
            title="Create a new customer"
            aria-label="New customer"
            onClick={onNewCustomer}
          >
            New
          </Btn>
        </div>
      )}

      {soldBy}

      {(exempt || loyalty || storeCreditBalance > 0 || taxExemptOverride) && (
        <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2.5 gap-y-1 text-ink3')}>
          {taxExemptOverride ? (
            <span className="inline-flex items-center gap-1 rounded bg-warnbg px-1.5 py-0.5 font-medium text-warn">
              <ShieldCheckIcon aria-hidden="true" className="size-3" />
              Tax exempt: {taxExemptOverride.reason}
              {onClearTaxExempt && (
                <button
                  type="button"
                  aria-label="Remove tax-exempt override"
                  onClick={onClearTaxExempt}
                  className="ms-0.5 rounded hover:bg-black/10"
                >
                  <XIcon className="size-3" />
                </button>
              )}
            </span>
          ) : (
            exempt && <span>Tax exempt: no tax is charged.</span>
          )}
          {loyalty && (
            <span className="inline-flex items-center gap-1 text-[var(--eh-ink)]">
              <SparklesIcon aria-hidden="true" className="size-3" />
              {countOf(loyalty.points, 'point')}
              {loyalty.tier ? ` · ${loyalty.tier}` : ''}
              {loyalty.points > 0
                ? pointsRedeemable(loyalty.rate)
                  ? ` · worth ${money(loyalty.points * loyalty.rate)}`
                  : ` · ${POINTS_NOT_REDEEMABLE}`
                : ''}
            </span>
          )}
          {storeCreditBalance > 0 && (
            <span className="rounded bg-[var(--eh-soft)] px-1.5 py-0.5 font-medium tabular-nums text-[var(--eh-ink)]">
              Credit {money(storeCreditBalance)}
            </span>
          )}
        </div>
      )}

      {exchangeCredit && (
        <div
          className={cn(
            chromeText.xs,
            'flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-well px-2 py-1 text-ink',
          )}
        >
          <span>
            Exchange credit ({exchangeCredit.returnNumber}):{' '}
            <strong className="erp-num">{money(exchangeCredit.amount)}</strong>
          </span>
          {onClearExchange && (
            <Btn
              size="xs"
              variant="quiet"
              icon={<XIcon className="size-3" />}
              aria-label="Remove exchange credit"
              onClick={onClearExchange}
            />
          )}
        </div>
      )}
    </div>
  );
}

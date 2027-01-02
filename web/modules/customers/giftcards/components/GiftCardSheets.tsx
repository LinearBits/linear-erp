import { useEffect, useId, useRef, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { CopyIcon, KeyRoundIcon, ReplaceIcon, ShieldAlertIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { rescueFocus } from '@erp/components/focusRescue';
import { ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { BalanceBar } from './BalanceBar';
import { CardLedger } from './CardLedger';
import { ExpiryField } from './ExpiryField';
import {
  canCancel,
  canReplace,
  canResetPin,
  canTopUp,
  cardCurrency,
  cardStatus,
  effectiveCardStatus,
  formatDay,
  keepsValueNote,
  knownBalance,
} from '../lib/giftCards';

function CopyButton({ value, label }: { readonly value: string; readonly label: string }) {
  const toast = useToast();
  return (
    <Btn
      size="xs"
      variant="ghost"
      icon={<CopyIcon className="size-3" />}
      aria-label={`Copy ${label}`}
      onClick={() => {
        void writeTextToClipboard(value).then((ok) =>
          ok
            ? toast.push(`${label} copied`, 'success')
            : toast.push(`Could not copy the ${label.toLowerCase()}`, 'error'),
        );
      }}
    >
      Copy
    </Btn>
  );
}

/** A card number and PIN, shown once after an issue or a PIN reset. */
export function PinSheet({
  title,
  cardNumber,
  pin,
  pinWithheld = false,
  onClose,
}: {
  readonly title: string;
  readonly cardNumber: string;
  readonly pin: string;
  readonly pinWithheld?: boolean | undefined;
  readonly onClose: () => void;
}) {
  return (
    <Sheet
      open
      onClose={onClose}
      title={title}
      footer={
        <Btn variant="primary" onClick={onClose}>
          Done
        </Btn>
      }
    >
      <ErpStack>
        <div className="erp-hero flex flex-col gap-3 rounded-[var(--radius)] border p-4">
          <div>
            <p className={cn(chromeText.xs, 'text-ink3')}>Card number</p>
            <p className="flex items-center gap-2">
              <span className="font-mono text-lg font-semibold tracking-wider text-ink">
                {cardNumber}
              </span>
              <CopyButton value={cardNumber} label="Card number" />
            </p>
          </div>
          {pin ? (
            <div>
              <p className={cn(chromeText.xs, 'text-ink3')}>PIN</p>
              <p className="flex items-center gap-2">
                <span className="font-mono text-2xl font-semibold tracking-[0.3em] text-ink">
                  {pin}
                </span>
                <CopyButton value={pin} label="PIN" />
              </p>
            </div>
          ) : null}
        </div>
        <p className={cn(chromeText.sm, 'flex items-start gap-2 text-ink2')}>
          <ShieldAlertIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-warn" />
          {pinWithheld
            ? 'This card was issued before; its PIN was shown then and is not shown again. A manager can reset it.'
            : 'The PIN is shown only now. Give it to the customer before closing this panel; a manager can reset it later.'}
        </p>
      </ErpStack>
    </Sheet>
  );
}

function Row({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 break-words text-ink')}>{children}</dd>
    </div>
  );
}

/**
 * One card: its balance and dates, with top up, PIN reset, and cancel. A card
 * that still holds money is never offered a cancel (the value would be lost);
 * an active one is offered a replacement instead, which moves the balance.
 */
export function CardSheet({
  card,
  currency,
  busy,
  onClose,
  onTopUp,
  onResetPin,
  onCancelCard,
  onReplaceCard,
  onPrevious,
  onNext,
  onRefresh,
  stale,
}: {
  readonly card: ErpRecord;
  readonly currency: string | undefined;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onTopUp: () => void;
  readonly onResetPin: () => void;
  readonly onCancelCard: () => void;
  readonly onReplaceCard: () => void;
  readonly onPrevious?: (() => void) | undefined;
  readonly onNext?: (() => void) | undefined;
  readonly onRefresh?: (() => void) | undefined;
  readonly stale?: boolean | undefined;
}) {
  const can = useErpCan();
  const noteId = useId();
  const mayEdit = can('gift_cards:edit');
  const ownCurrency = cardCurrency(card, currency);
  const money = (value: number) => formatMoney(value, ownCurrency);
  const customerId = typeof card['customer_id'] === 'string' ? card['customer_id'] : '';
  const currentBalance = knownBalance(card);
  const balance = currentBalance ?? 0;
  const initial = Number(card['initial_balance']) || 0;
  const status = cardStatus(effectiveCardStatus(card));
  const keepsValue = mayEdit ? keepsValueNote(card, money(balance)) : null;
  const heroRef = useRef<HTMLDivElement>(null);
  // Cancelling removes the focused Cancel card button; keep focus in the sheet.
  useEffect(() => {
    rescueFocus(heroRef);
  }, [status.value]);
  const disabled = busy || Boolean(stale);
  return (
    <Sheet
      open
      onClose={onClose}
      title={String(card['card_number'] ?? 'Gift card')}
      subtitle={status.label}
      footer={
        mayEdit && (
          <>
            {canCancel(card) && (
              <Btn variant="danger" onClick={onCancelCard} disabled={disabled}>
                Cancel card
              </Btn>
            )}
            {canReplace(card) && (
              <Btn
                variant="ghost"
                icon={<ReplaceIcon className="size-3.5" />}
                onClick={onReplaceCard}
                disabled={disabled}
                aria-describedby={keepsValue ? noteId : undefined}
              >
                Replace card
              </Btn>
            )}
            {canResetPin(card) && (
              <Btn
                variant="ghost"
                icon={<KeyRoundIcon className="size-3.5" />}
                onClick={onResetPin}
                disabled={disabled}
              >
                Reset PIN
              </Btn>
            )}
            {canTopUp(card) && (
              <Btn variant="primary" onClick={onTopUp} disabled={disabled}>
                Top up
              </Btn>
            )}
          </>
        )
      }
    >
      <ErpStack>
        <div className="flex flex-wrap items-center gap-2">
          {onPrevious && (
            <Btn size="xs" variant="quiet" onClick={onPrevious} disabled={busy}>
              Previous card
            </Btn>
          )}
          {onNext && (
            <Btn size="xs" variant="quiet" onClick={onNext} disabled={busy}>
              Next card
            </Btn>
          )}
          {onRefresh && (
            <Btn size="xs" variant="quiet" onClick={onRefresh} disabled={busy && !stale}>
              Refresh card
            </Btn>
          )}
          {typeof card['card_number'] === 'string' && card['card_number'] && (
            <CopyButton value={card['card_number']} label="card number" />
          )}
        </div>
        {stale && (
          <p role="alert" className={cn(chromeText.sm, 'text-ink2')}>
            Refresh this card to verify its balance before making changes.
          </p>
        )}
        <div
          ref={heroRef}
          tabIndex={-1}
          className="erp-hero rounded-[var(--radius)] border p-4 outline-none"
        >
          <p className={cn(chromeText.xs, 'text-ink3')}>Balance</p>
          <p className="text-3xl font-semibold tabular-nums text-ink">
            {currentBalance === null ? 'Unavailable' : money(balance)}
          </p>
          {currentBalance !== null && (
            <BalanceBar balance={balance} initial={initial} className="mt-2" />
          )}
          <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>{`Issued with ${money(initial)}`}</p>
        </div>
        <dl className="m-0 grid grid-cols-2 gap-3">
          <Row label="Status">
            <StatusChip option={status} />
          </Row>
          <Row label="Customer">
            {customerId ? (
              <Link
                to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`}
                className={cn(focusRing, 'rounded text-[var(--eh-ink)] hover:underline')}
              >
                {String(card['customer_name'] ?? '') || 'Open profile'}
              </Link>
            ) : (
              'None'
            )}
          </Row>
          <Row label="Issued">{formatDay(card['issued_date'] ?? card['created_at'])}</Row>
          <Row label="Expires">
            <ExpiryField card={card} mayEdit={mayEdit && !disabled} currency={ownCurrency} />
          </Row>
          <Row label="Currency">{ownCurrency || '—'}</Row>
          <Row label="Issued by">{String(card['issued_by'] ?? '') || '—'}</Row>
        </dl>
        {typeof card['notes'] === 'string' && card['notes'].trim() && (
          <p className={cn(chromeText.sm, 'whitespace-pre-line text-ink2')}>{card['notes']}</p>
        )}
        {typeof card.id === 'string' && (
          <PanelBoundary what="the card’s ledger" resetKeys={[card.id]} bare>
            <CardLedger cardId={card.id} currency={ownCurrency} />
          </PanelBoundary>
        )}
        {keepsValue && (
          <p id={noteId} className={cn(chromeText.sm, 'text-ink2')}>
            {keepsValue}
          </p>
        )}
        {mayEdit && (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Only a manager can reset a PIN, replace a card, or give goodwill value; the server
            checks.
          </p>
        )}
      </ErpStack>
    </Sheet>
  );
}

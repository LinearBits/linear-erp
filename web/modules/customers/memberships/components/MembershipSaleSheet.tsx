import { CopyButton } from '@erp/components/CopyButton';
import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { createRetryKey } from '@erp/kit/retryKey';
import { useErpCan } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  invalidateAfterSale,
  priceText,
  quoteTerms,
  saleDone,
  useMembershipQuote,
  type MembershipSale,
} from '../lib/membershipSale';
import { MemberPeriodsPanel } from './MemberPeriodsPanel';

const OPEN_TIERS = { status: 'active' } as const;

/**
 * Sells a customer a membership, or one more period of one they hold, and
 * raises its invoice. It shows the server's own price and dates before
 * anything is recorded; a sale that would now cover other days is refused.
 * Mount it while open.
 */
export function MembershipSaleSheet({
  memberId: renewing = '',
  customerId: startCustomer = '',
  onClose,
  onSaved,
}: {
  /** The membership to renew; left out sells a new one. */
  readonly memberId?: string | undefined;
  readonly customerId?: string | undefined;
  readonly onClose: () => void;
  readonly onSaved?: (() => void) | undefined;
}) {
  const toast = useToast();
  const can = useErpCan();
  const formId = useId();
  const formRef = useRef<HTMLElement>(null);
  const retry = useRef(createRetryKey());
  const [memberId, setMemberId] = useState(renewing);
  const [customerId, setCustomerId] = useState(startCustomer);
  const [tierId, setTierId] = useState('');
  const [number, setNumber] = useState('');
  const [missing, setMissing] = useState<'customer' | 'tier' | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const writing = useRef(false);
  const renew = memberId !== '';
  const quote = useMembershipQuote({ memberId, customerId, tierId });
  const offer = quote.data;
  const quoteUnavailable = quote.loading || Boolean(quote.error || quote.lastError);
  const mayRenew = can('members:edit');
  const dirty = tierId !== '' || number.trim() !== '' || (!renew && customerId !== startCustomer);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: renew ? 'The renewal has not been recorded.' : 'The membership has not been sold.',
  });
  const close = () => {
    if (!saving) guard(onClose);
  };

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const change = (set: (value: string) => void) => (value: string) => {
    set(value);
    setMissing(null);
    setError(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (writing.current || quoteUnavailable) return;
    const gap = renew ? null : !customerId ? 'customer' : !tierId ? 'tier' : null;
    setMissing(gap);
    if (gap) {
      setFailedTries((n) => n + 1);
      return;
    }
    if (!offer?.allowed || !offer.starts_on || (renew && !mayRenew)) return;
    const payload = {
      ...(renew
        ? { id: memberId, membership_tier_id: tierId }
        : { customer_id: customerId, membership_tier_id: tierId, member_number: number.trim() }),
      starts_on: offer.starts_on ?? '',
    };
    setError(null);
    writing.current = true;
    setSaving(true);
    try {
      const sale = await callErpFunction<MembershipSale>(
        renew ? 'renewMembership' : 'sellMembership',
        { ...payload, idempotency_key: retry.current.keyFor(JSON.stringify(payload)) },
      );
      retry.current.settle();
      invalidateAfterSale();
      toast.push(saleDone(sale, renew), sale.started ? 'success' : 'info');
      onSaved?.();
      onClose();
    } catch (err) {
      retry.current.settle(err);
      quote.reload();
      setError(
        err instanceof Error && err.message ? err.message : 'Nothing was recorded. Try again.',
      );
    } finally {
      writing.current = false;
      setSaving(false);
    }
  };

  const verb = renew ? 'Renew' : 'Sell';
  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={close}
        title={renew ? 'Renew membership' : 'Sell a membership'}
        subtitle="Raises the invoice. The membership starts when that invoice is issued."
        footer={
          <>
            <Btn variant="quiet" onClick={close} disabled={saving}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              loading={saving}
              disabled={
                saving ||
                quoteUnavailable ||
                (renew && !mayRenew) ||
                (offer !== undefined && !offer.allowed)
              }
            >
              {offer?.allowed && offer.price <= 0 ? `${verb} for free` : `${verb} and invoice`}
            </Btn>
          </>
        }
      >
        <ErpStack
          as="form"
          id={formId}
          ref={formRef}
          noValidate
          inert={saving}
          onSubmit={(e) => void submit(e)}
        >
          {!renew && (
            <Field
              label="Customer"
              required
              error={missing === 'customer' ? 'Choose the customer.' : undefined}
            >
              <RefPicker
                entity="Customer"
                name="customer_id"
                label="Customer"
                value={customerId}
                onChange={change(setCustomerId)}
              />
            </Field>
          )}
          <Field
            label="Tier"
            required={!renew}
            hint={renew ? 'Leave empty to keep the tier they hold.' : undefined}
            error={missing === 'tier' ? 'Choose the tier.' : undefined}
          >
            <RefPicker
              entity="MembershipTier"
              filter={OPEN_TIERS}
              name="membership_tier_id"
              label="Tier"
              value={tierId}
              onChange={change(setTierId)}
              allowCreate={false}
            />
          </Field>
          {!renew && (
            <Field label="Member number" hint="Optional: the number on their card.">
              <TextInput
                placeholder="M-1042"
                name="member_number"
                value={number}
                maxLength={60}
                autoComplete="off"
                onChange={(e) => change(setNumber)(e.target.value)}
              />
            </Field>
          )}
          <div aria-live="polite">
            {quote.error || quote.lastError ? (
              <LoadFailed
                quiet
                what="the price"
                error={quote.error ?? quote.lastError ?? ''}
                onRetry={quote.reload}
              />
            ) : quote.loading ? (
              <Skeleton className="h-12 w-full" ariaLabel="Working out the price" />
            ) : !offer ? null : offer.allowed ? (
              <dl className="m-0 flex flex-col gap-0.5 rounded border border-edge bg-panel2 px-3 py-2">
                <dt className={cn(chromeText.xs, 'text-ink3')}>{quoteTerms(offer)}</dt>
                <dd className={cn(chromeText.base, 'erp-num m-0 text-start font-medium text-ink')}>
                  {priceText(offer.price, offer.currency)}
                </dd>
                <dd className="m-0">
                  <CopyButton
                    text="Copy quote"
                    value={`${quoteTerms(offer)}\n${priceText(offer.price, offer.currency)}`}
                  />
                </dd>
              </dl>
            ) : (
              <div className="flex flex-wrap items-center gap-2">
                <p className={cn(chromeText.sm, 'm-0 min-w-0 flex-1 text-warn')}>{offer.reason}</p>
                {!renew && mayRenew && offer.member_id && (
                  <Btn
                    variant="ghost"
                    onClick={() => {
                      setMemberId(offer.member_id ?? '');
                      setTierId('');
                    }}
                  >
                    Renew it
                  </Btn>
                )}
              </div>
            )}
          </div>
          {error && <ErpFormError>{error}</ErpFormError>}
        </ErpStack>
        {renew && (
          <ErpSection title="Paid periods" level={3} flush className="mt-4">
            <MemberPeriodsPanel memberId={memberId} />
          </ErpSection>
        )}
      </Sheet>
      {prompt}
    </>
  );
}

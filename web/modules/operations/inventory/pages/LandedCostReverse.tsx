import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { num } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Timestamp } from '@erp/components/Timestamp';
import { refreshStock } from '../lib/fields';

export function ReversedNotice({ at, reason }: { readonly at: string; readonly reason: string }) {
  return (
    <p className={cn(chromeText.sm, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}>
      Reversed {at && <Timestamp value={at} show="date" />}
      {reason && `: ${reason}`}
    </p>
  );
}

/** Takes an allocated landed cost back out of stock and the books (`reverseLandedCost`). */
export function ReverseLandedCostForm({
  id,
  reason,
  onReason,
  money,
  onBusy,
  onClose,
}: {
  readonly id: string;
  readonly reason: string;
  readonly onReason: (reason: string) => void;
  readonly money: (n: number) => string;
  readonly onBusy: (busy: boolean) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const errorId = useId();
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    if (!reason.trim()) {
      setError('Say why it is reversed.');
      return;
    }
    setSaving(true);
    onBusy(true);
    setError(null);
    try {
      const done = await callErpFunction<Record<string, unknown>>('reverseLandedCost', {
        id,
        reason: reason.trim(),
      });
      toast.push(
        `Landed cost reversed: ${money(num(done['from_stock']))} left stock and ${money(num(done['from_cost_of_sales']))} left cost of sales`,
        'success',
      );
      invalidateErpResources('entity:LandedCost:');
      invalidateErpResources('entity:GoodsReceipt:landed');
      refreshStock();
      onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'The landed cost was not reversed.',
      );
      setSaving(false);
    } finally {
      onBusy(false);
    }
  };

  return (
    <form
      aria-label="Reverse this landed cost"
      className="flex flex-col gap-3 rounded-[var(--radius)] border border-edge p-3"
      onSubmit={(e) => void submit(e)}
    >
      <p className={cn(chromeText.sm, 'text-ink2')}>
        What the stock on hand still carries leaves its average cost, and the rest leaves cost of
        sales. You can then enter the right amount.
      </p>
      {error && <ErpFormError id={errorId}>{error}</ErpFormError>}
      <Field label="Reason" required>
        <TextInput
          placeholder="The freight bill was for another shipment."
          autoFocus
          value={reason}
          maxLength={200}
          aria-invalid={(error !== null && !reason.trim()) || undefined}
          aria-describedby={error ? errorId : undefined}
          onChange={(e) => onReason(e.target.value)}
        />
      </Field>
      <div className="flex justify-end gap-2">
        <Btn variant="quiet" onClick={onClose} disabled={saving}>
          Keep it
        </Btn>
        <Btn variant="danger" type="submit" loading={saving}>
          Reverse landed cost
        </Btn>
      </div>
    </form>
  );
}

import { useRef, useState } from 'react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { errorText } from '@erp/components/useEntityTableParams';
import { RefusedStockUnitsSheet, type RefusedStockLine } from './RefusedStockUnitsSheet';

export interface RefusedStockPosting {
  readonly id: string;
  readonly invoice_id: string;
  readonly invoice_number?: string;
  readonly operation: string;
  readonly reason: string;
  readonly failed_at: string;
  /** The lines whose serial numbers or batches a person can choose. */
  readonly lines?: readonly RefusedStockLine[];
}

const OPERATION_LABELS: Readonly<Record<string, string>> = {
  issue_invoice: 'Ship an issued invoice',
  restock_voided_invoice: 'Restock a voided invoice',
  restock_credit_note: 'Restock a credit note',
  unstock_voided_credit_note: 'Take back a voided credit note',
};

export const REFUSED_STOCK_KEY = 'inventory:refused-stock-postings';

/**
 * Invoice stock movements that were queued while inventory was off or
 * unreachable and that inventory then kept refusing (linear-erp
 * `listRefusedStockPostings`): the invoice stands but its stock never moved.
 * Retry once the stock is there, choose the units of goods tracked by serial
 * number or batch, or dismiss one already put right by hand.
 */
export function RefusedStockPanel({ canEdit }: { readonly canEdit: boolean }) {
  const toast = useToast();
  const list = useErpResource(REFUSED_STOCK_KEY, (signal) =>
    callErpFunction<readonly RefusedStockPosting[] | null>('listRefusedStockPostings', {}, signal),
  );
  const [busy, setBusy] = useState<string | null>(null);
  const busyRef = useRef(false);
  const [choosing, setChoosing] = useState<string | null>(null);
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const rows = list.data ?? [];
  // The list covers the whole company; a role held to some branches has no part in it.
  if (list.errorStatus === 403) return null;
  if (list.error) {
    return (
      <ErpSection title="Stock that did not move" padded>
        <LoadFailed
          what="the refused stock postings"
          error={list.error}
          onRetry={list.reload}
          quiet
        />
      </ErpSection>
    );
  }
  if (rows.length === 0) return null;

  const moved = () => {
    invalidateErpResources(REFUSED_STOCK_KEY);
    invalidateErpResources('entity:StockLevel:');
    invalidateErpResources('entity:StockMovement:');
    toast.push('Stock moved', 'success');
  };
  const chosen = rows.find((row) => row.id === choosing);

  const close = async (
    row: RefusedStockPosting,
    fn: 'retryRefusedStockPosting' | 'dismissRefusedStockPosting',
  ) => {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(row.id);
    setErrors((prev) => ({ ...prev, [row.id]: '' }));
    try {
      await callErpFunction(fn, { id: row.id });
      if (fn === 'retryRefusedStockPosting') {
        moved();
        return;
      }
      invalidateErpResources(REFUSED_STOCK_KEY);
      toast.push('Dismissed', 'success');
    } catch (err) {
      setErrors((prev) => ({ ...prev, [row.id]: errorText(err, 'The stock did not move.') }));
    } finally {
      busyRef.current = false;
      setBusy(null);
    }
  };

  return (
    <ErpSection id="refused-stock" title="Stock that did not move" count={rows.length} padded>
      <p className="text-sm text-ink2">
        These invoices were issued while stock could not be moved, and moving it was refused. Retry
        once the stock is there, choose the serial numbers or batches if none were chosen, or
        dismiss one you already put right by hand.
      </p>
      <ul className="mt-2 flex flex-col divide-y divide-edge">
        {rows.map((row) => (
          <li key={row.id} className="flex flex-col gap-1 py-2">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <span className="font-semibold text-ink">
                {row.invoice_number || 'Invoice'} ·{' '}
                {OPERATION_LABELS[row.operation] ?? row.operation}
              </span>
              <span className="text-xs text-ink3">{formatDateTime(row.failed_at)}</span>
            </div>
            {row.reason && <p className="text-sm text-ink2">{row.reason}</p>}
            {errors[row.id] && <ErpFormError>{errors[row.id]}</ErpFormError>}
            {canEdit && (
              <div className="flex gap-2">
                <Btn
                  size="sm"
                  variant="primary"
                  loading={busy === row.id}
                  disabled={busy !== null}
                  onClick={() => void close(row, 'retryRefusedStockPosting')}
                >
                  Retry
                </Btn>
                {!!row.lines?.length && (
                  <Btn size="sm" disabled={busy !== null} onClick={() => setChoosing(row.id)}>
                    Choose units
                  </Btn>
                )}
                <Btn
                  size="sm"
                  disabled={busy !== null}
                  onClick={() => void close(row, 'dismissRefusedStockPosting')}
                >
                  Dismiss
                </Btn>
              </div>
            )}
          </li>
        ))}
      </ul>
      {chosen && (
        <RefusedStockUnitsSheet
          posting={chosen}
          onClose={() => setChoosing(null)}
          onMoved={() => {
            setChoosing(null);
            moved();
          }}
        />
      )}
    </ErpSection>
  );
}

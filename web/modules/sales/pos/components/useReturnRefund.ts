import { useEffect, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { approvalNeedFrom, type ApprovalNeed } from '../lib/approval';
import { newIdempotencyKey } from '../lib/checkout';
import { errorText } from '../lib/errors';
import {
  captureOfflineQueueScope,
  isLikelyOfflineError,
  listOfflineEntries,
  putOfflineEntry,
  saleHasWaitingReturn,
  scopeIsCurrent,
  type OfflineQueueScope,
} from '../lib/offlineQueue';
import {
  parseRefunds,
  type OfflineRefund,
  type RefundMethod,
  type ReturnPick,
} from '../lib/returns';
import { useAttemptKey } from '../lib/usePos';
import { confirmedTransactionId } from '../lib/transactionResult';
import type { ReturnDoneSummary } from './ReturnParts';
import { invalidateSaleReads } from '../lib/saleReads';

type Tokens = Readonly<Record<string, string>>;

const WAITING_TEXT =
  'A refund of this sale is waiting in the offline queue. Sync the queue before refunding more of it.';

/** The products of a `processReturn` request; undefined (every product) when it names none. */
function returnedProducts(payload: Record<string, unknown>): readonly string[] | undefined {
  const items = Array.isArray(payload['items']) ? payload['items'] : [];
  const ids = items.flatMap((item: { product_id?: unknown } | null) =>
    typeof item?.product_id === 'string' ? [item.product_id] : [],
  );
  return ids.length > 0 ? ids : undefined;
}

/** What a refund needs to wait in the till's offline queue when the server cannot be reached. */
export interface OfflineReturnContext {
  readonly registerId: string;
  readonly sessionId: string;
  readonly currency: string;
  /** The refund the server previewed. */
  readonly net: number;
  readonly summary: string;
  /** Whether this refund may wait offline, with the approvals it carries. */
  readonly check: (tokens: Tokens) => OfflineRefund;
  readonly onSaved?: (() => void) | undefined;
}

/**
 * Refunding a till return (`processReturn`) under one idempotency key per
 * distinct request, with the manager approvals the server asks for (over the
 * limit, cash back on a card sale), by request field. An approval is bound to
 * the refund it covers: another sale, other lines, or another refund method
 * ask again. When the connection drops, a refund the till pays itself (see
 * `offlineRefund`) waits in the offline queue under the same key and books
 * when the till reconnects; one sale has at most one refund waiting there.
 */
export function useReturnRefund({
  saleId,
  picks,
  method,
  reason,
  offline,
}: {
  readonly saleId: string;
  readonly picks: readonly ReturnPick[];
  readonly method: RefundMethod;
  readonly reason?: string;
  readonly offline?: OfflineReturnContext | null | undefined;
}) {
  const toast = useToast();
  const attempt = useAttemptKey('return');
  const [busy, setBusy] = useState(false);
  const refundingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<ReturnDoneSummary | null>(null);
  const [approvals, setApprovals] = useState<Tokens>({});
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);

  const picksSignature = picks
    .filter((p) => p.quantity > 0)
    .map(
      (p) =>
        `${p.index}:${p.quantity}:${p.condition}:${p.restock ? 1 : 0}:${p.reason}:${JSON.stringify(p.units ?? null)}`,
    )
    .join('|');

  useEffect(() => {
    setApprovals({});
    setApproval(null);
  }, [saleId, method, reason, picksSignature]);

  /** Whether a refund of this sale already waits in the queue; IndexedDB errors propagate. */
  const refundWaiting = async (registerId: string) =>
    saleHasWaitingReturn(await listOfflineEntries(registerId), saleId);

  const queueOffline = async (
    context: OfflineReturnContext,
    scope: OfflineQueueScope,
    payload: Record<string, unknown>,
    tokens: Tokens,
    idempotencyKey: string,
    message: string,
  ) => {
    const verdict = context.check(tokens);
    if (!verdict.ok) {
      setError(`The connection dropped. ${verdict.why}`);
      return;
    }
    await putOfflineEntry({
      id: newIdempotencyKey('offline-return'),
      kind: 'return',
      idempotencyKey,
      registerId: context.registerId,
      sessionId: context.sessionId,
      saleId,
      amount: context.net,
      currency: context.currency,
      summary: context.summary,
      payload: { ...payload, ...tokens },
      createdAt: new Date().toISOString(),
      status: 'pending',
      attempts: 1,
      lastError: message,
      scope,
    });
    if (!scopeIsCurrent(scope)) return;
    attempt.done();
    setDone({
      offline: true,
      number: '',
      net: context.net,
      refunds: [{ method: verdict.method, amount: context.net, status: 'queued' }],
    });
    toast.push('Connection lost — refund saved to the offline queue', 'warn');
    context.onSaved?.();
  };

  const refund = async (payload: Record<string, unknown>, tokens: Tokens = approvals) => {
    if (refundingRef.current) return;
    refundingRef.current = true;
    const idempotencyKey = attempt.keyFor(JSON.stringify({ ...payload, ...tokens }));
    setBusy(true);
    setError(null);
    setApproval(null);
    let scope: OfflineQueueScope | undefined;
    try {
      scope = captureOfflineQueueScope();
    } catch {
      scope = undefined;
    }
    try {
      if (offline) {
        let waiting: boolean;
        try {
          waiting = await refundWaiting(offline.registerId);
        } catch (err) {
          setError(
            errorText(
              err,
              'Could not verify offline refunds on this device. Retry before refunding.',
            ),
          );
          return;
        }
        if (waiting) {
          setError(WAITING_TEXT);
          return;
        }
      }
      const res = await callErpFunction<Record<string, unknown> | null>('processReturn', {
        ...payload,
        ...tokens,
        idempotency_key: idempotencyKey,
      });
      const returnId = confirmedTransactionId(res, 'return');
      attempt.done();
      // The server's split is what was paid: a points share goes back as points, not cash.
      setDone({
        returnId,
        number: String(res?.['return_number'] ?? ''),
        net: Number(res?.['net_refund']) || 0,
        refunds: parseRefunds(res?.['refunds']),
      });
      toast.push('Return refunded', 'success');
      invalidateSaleReads(returnedProducts(payload));
      invalidateErpResources(`pos:receipt-html:${saleId}`);
    } catch (err) {
      const need = approvalNeedFrom(err, { saleId });
      const message = errorText(err, 'The return was not processed.');
      if (need) {
        setApproval(need);
        setError(need.refused ? null : `${message}.`);
      } else if (offline && scope && isLikelyOfflineError(err)) {
        try {
          await queueOffline(offline, scope, payload, tokens, idempotencyKey, message);
        } catch (storageError) {
          setError(
            errorText(
              storageError,
              'The refund could not be saved offline. Keep it open and retry.',
            ),
          );
        }
      } else setError(message);
    } finally {
      refundingRef.current = false;
      setBusy(false);
    }
  };

  return {
    busy,
    error,
    setError,
    done,
    approval,
    refund,
    /** Adds a manager's token for `field` and closes the question; returns every token for the retry. */
    approve: (field: string, token: string): Tokens => {
      const next = { ...approvals, [field]: token };
      setApprovals(next);
      setApproval(null);
      setError(null);
      return next;
    },
    /** Another return: the summary and error go. */
    reset: () => {
      setDone(null);
      setError(null);
    },
  };
}

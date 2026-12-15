import { callErpFunction } from '@erp-platform/api/client';
import { num } from '@erp/kit/salesAnalytics';

/**
 * Money settled after the fact: exchange credit earlier returns left on a
 * sale, and a supervisor's resolution of an offline sale or return the server
 * refused when it was replayed.
 */

interface SaleExchangeCreditItem {
  readonly returnId: string;
  readonly returnNumber: string;
  readonly amount: number;
}

export interface SaleExchangeCreditSummary {
  readonly credits: readonly SaleExchangeCreditItem[];
  readonly total: number;
  readonly hasCustomer: boolean;
}

export async function getSaleExchangeCredit(
  saleId: string,
  signal?: AbortSignal,
): Promise<SaleExchangeCreditSummary> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getSaleExchangeCredit',
    { sale_id: saleId },
    signal,
  );
  const rawCredits = Array.isArray(res?.['credits'])
    ? (res['credits'] as Record<string, unknown>[])
    : [];
  return {
    credits: rawCredits.map((c) => ({
      returnId: String(c['return_id'] ?? ''),
      returnNumber: String(c['return_number'] ?? ''),
      amount: num(c['amount']),
    })),
    total: num(res?.['total']),
    hasCustomer: res?.['has_customer'] === true,
  };
}

export async function refundExchangeCredit(input: {
  readonly returnId: string;
  readonly refundMethod: 'cash' | 'store_credit';
  readonly registerId: string;
  readonly sessionId: string;
  readonly approvalToken?: string | undefined;
  readonly cashRefundApprovalToken?: string | undefined;
}): Promise<Record<string, unknown> | null> {
  return callErpFunction<Record<string, unknown> | null>('refundExchangeCredit', {
    return_id: input.returnId,
    refund_method: input.refundMethod,
    register_id: input.registerId,
    session_id: input.sessionId,
    ...(input.approvalToken ? { approval_token: input.approvalToken } : {}),
    ...(input.cashRefundApprovalToken
      ? { cash_refund_approval_token: input.cashRefundApprovalToken }
      : {}),
  });
}

interface OfflineDiscardResult {
  readonly success: boolean;
  readonly status: string;
  readonly saleId?: string | undefined;
  readonly saleNumber?: string | undefined;
}

export async function discardOfflineSale(input: {
  readonly idempotencyKey: string;
  readonly approvalToken?: string | undefined;
  readonly amount: number;
  readonly reason: string;
  readonly registerId: string;
  readonly sessionId: string;
}): Promise<OfflineDiscardResult> {
  const res = await callErpFunction<Record<string, unknown> | null>('discardOfflineSale', {
    idempotency_key: input.idempotencyKey,
    ...(input.approvalToken ? { approval_token: input.approvalToken } : {}),
    amount: input.amount,
    reason: input.reason.trim(),
    register_id: input.registerId,
    session_id: input.sessionId,
  });
  return {
    success: res?.['success'] === true,
    status: String(res?.['status'] ?? ''),
    saleId: typeof res?.['sale_id'] === 'string' ? res['sale_id'] : undefined,
    saleNumber: typeof res?.['sale_number'] === 'string' ? res['sale_number'] : undefined,
  };
}

interface OfflineReturnResolutionResult {
  readonly success: boolean;
  readonly action: string;
  readonly status: string;
  readonly returnId?: string | undefined;
  readonly returnNumber?: string | undefined;
}

export async function resolveOfflineReturn(input: {
  readonly action: 'discard' | 'retry';
  readonly idempotencyKey: string;
  readonly approvalToken?: string | undefined;
  readonly reason: string;
  readonly amount: number;
  readonly saleId?: string | undefined;
  readonly registerId: string;
  readonly sessionId: string;
}): Promise<OfflineReturnResolutionResult> {
  const res = await callErpFunction<Record<string, unknown> | null>('resolveOfflineReturn', {
    action: input.action,
    idempotency_key: input.idempotencyKey,
    ...(input.approvalToken ? { approval_token: input.approvalToken } : {}),
    reason: input.reason.trim(),
    amount: input.amount,
    ...(input.saleId ? { sale_id: input.saleId } : {}),
    register_id: input.registerId,
    session_id: input.sessionId,
  });
  return {
    success: res?.['success'] === true,
    action: String(res?.['action'] ?? input.action),
    status: String(res?.['status'] ?? ''),
    returnId: typeof res?.['return_id'] === 'string' ? res['return_id'] : undefined,
    returnNumber: typeof res?.['return_number'] === 'string' ? res['return_number'] : undefined,
  };
}

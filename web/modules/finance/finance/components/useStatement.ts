import { callErpFunction } from '@erp-platform/api/client';
import { currentSelection } from '@erp-platform/api/session';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';

export type StatementFunction =
  | 'getProfitLoss'
  | 'getBalanceSheet'
  | 'getCashFlow'
  | 'getTrialBalance';

/** The reports payload for a window: the open company and the posting days (inclusive). */
export function statementPayload(from: string | undefined, to: string): Record<string, unknown> {
  const companyId = currentSelection()?.companyId;
  return {
    ...(companyId ? { company_id: companyId } : {}),
    ...(from ? { date_from: from } : {}),
    date_to: to,
  };
}

/**
 * One statement over a posting window (`from` empty = since the first
 * posting; the balance sheet reads only `to`). `null` skips the read.
 */
export function useStatement<T>(
  fn: StatementFunction,
  window: { readonly from?: string | undefined; readonly to: string } | null,
): ErpResource<T> {
  return useReviewResource<T>(
    window ? `fn:${fn}:${window.from ?? ''}:${window.to}` : null,
    (signal) => callErpFunction<T>(fn, statementPayload(window?.from, window?.to ?? ''), signal),
  );
}

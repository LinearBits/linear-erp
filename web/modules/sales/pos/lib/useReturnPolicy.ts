import { useMemo } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { itemsInCart } from './cart';
import { evaluatePosReturnPolicy } from './posPolicies';
import { saleAgeDays, type ReturnPick } from './returns';

/**
 * What the store's return policy says about the goods coming back
 * (`evaluatePosReturnPolicy`), from the sale's age, the reason, how many
 * items, and what they are worth. Nothing is read until something is chosen.
 */
export function useReturnPolicy({
  record,
  saleId,
  reason,
  chosen,
  returnValue,
}: {
  readonly record: ErpRecord | undefined;
  readonly saleId: string;
  readonly reason: string;
  readonly chosen: readonly ReturnPick[];
  readonly returnValue: number;
}) {
  const ageDays = useMemo(() => saleAgeDays(record, Date.now()), [record]);
  const itemCount = itemsInCart(chosen);
  const key =
    record && chosen.length > 0
      ? `pos:return-policy:${saleId}:${ageDays}:${reason}:${itemCount}:${returnValue}`
      : null;
  return useErpResource(key, (signal) =>
    evaluatePosReturnPolicy({ saleAgeDays: ageDays, reason, itemCount, returnValue }, signal),
  );
}

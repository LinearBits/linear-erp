import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';

/** The `disposeAsset` payload for a sale at the typed proceeds, or an error for a bad amount. */
export function saleDisposal(record: ErpRecord, input: ErpActionInput): Record<string, unknown> {
  const proceeds = typeof input.value === 'number' ? input.value : Number.NaN;
  if (!Number.isFinite(proceeds) || proceeds < 0) {
    throw new Error('Enter what the asset sold for, zero or more.');
  }
  return {
    id: record.id,
    proceeds,
    ...(input.reason ? { reason: input.reason } : {}),
  };
}

/**
 * Sells an asset in use: the proceeds go to the bank and the difference from
 * its book value is the gain or loss on disposal (`disposeAsset`).
 */
export const SELL_ASSET: ErpEntityAction = {
  id: 'sell',
  label: 'Sell',
  from: ['active'],
  danger: true,
  confirm:
    'Takes the asset off the books today: the proceeds go to the bank and the difference from its book value is a gain or loss.',
  input: { key: 'proceeds', label: 'Sale proceeds', type: 'money', required: true },
  reason: { label: 'Buyer or note' },
  run: (record, input) => callErpFunction('disposeAsset', saleDisposal(record, input)),
  done: 'Asset sold',
};

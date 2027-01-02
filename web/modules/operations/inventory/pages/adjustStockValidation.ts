import { TRACKING_UNKNOWN } from '@erp/components/productTracking';

/** Why the adjustment cannot be posted, and the field to fix when there is one. */
export interface AdjustmentProblem {
  readonly message: string;
  readonly field?: 'quantity' | 'serials' | 'batch' | 'unitCost' | 'variant' | undefined;
}

export function validateAdjustment(input: {
  readonly productId: string;
  readonly warehouseId: string;
  readonly hasDirection: boolean;
  readonly variantReady: boolean;
  readonly variantError: unknown;
  readonly variantTruncated: boolean;
  readonly hasVariants: boolean;
  readonly variantId: string;
  readonly variantIds: readonly unknown[];
  readonly trackingKnown: boolean;
  readonly trackingFailed: unknown;
  readonly serialTracked: boolean;
  readonly batchTracked: boolean;
  readonly qty: number;
  readonly opening: boolean;
  readonly openingCost: number | null;
  readonly serials: readonly string[];
  readonly batch: string;
}): AdjustmentProblem | null {
  if (!input.productId || !input.warehouseId || !input.hasDirection) {
    return { message: 'Pick the product, the warehouse, and the reason.' };
  }
  if (!input.variantReady) {
    return {
      message:
        input.variantError || input.variantTruncated
          ? 'The variants did not load, so the stock could land on the wrong one. Load them again first.'
          : 'Still loading the variants of this product.',
    };
  }
  if (
    (input.hasVariants && !input.variantId) ||
    (input.variantId && !input.variantIds.includes(input.variantId))
  ) {
    return { message: 'Choose the product variant.', field: 'variant' };
  }
  if (!input.trackingKnown) {
    return {
      message: input.trackingFailed
        ? TRACKING_UNKNOWN
        : 'Still checking whether this product tracks serial numbers or batches.',
    };
  }
  if (!Number.isFinite(input.qty) || input.qty <= 0) {
    return input.serialTracked
      ? { message: 'Name the serial number of each unit.', field: 'serials' }
      : { message: 'Enter a quantity above zero.', field: 'quantity' };
  }
  if (input.qty >= 1e10 || Number(input.qty.toFixed(4)) !== input.qty) {
    return {
      message: 'Enter a quantity with up to four decimal places within the stock ledger range.',
      field: 'quantity',
    };
  }
  if (
    input.opening &&
    (input.openingCost === null ||
      !Number.isFinite(input.openingCost) ||
      input.openingCost < 0 ||
      input.openingCost >= 1e10 ||
      Number(input.openingCost.toFixed(4)) !== input.openingCost)
  ) {
    return {
      message: 'Enter a non-negative unit cost with up to four decimal places.',
      field: 'unitCost',
    };
  }
  if (input.serialTracked && new Set(input.serials).size !== input.serials.length) {
    return { message: 'A serial number is listed twice.', field: 'serials' };
  }
  if (input.batchTracked && !input.batch.trim()) {
    return { message: 'Name the batch the quantity moves in or out of.', field: 'batch' };
  }
  return null;
}

import type { ReactNode } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export interface Tracking {
  readonly serial: boolean;
  readonly batch: boolean;
}

const UNTRACKED: Tracking = { serial: false, batch: false };

function flag(record: ErpRecord | undefined, key: string): boolean {
  return record?.[key] === true;
}

interface TrackingLookup {
  /** Null until the flags load (and while their read has failed). */
  readonly of: ((productId: string, variantId: string) => Tracking) | null;
  /** A retry row when the flags could not be read; null otherwise. */
  readonly failed: ReactNode;
}

/**
 * Whether each product (or variant) tracks serial numbers or batches, as the
 * server decides it: a variant's flags add to its product's.
 */
export function useTracking(
  productIds: readonly string[],
  variantIds: readonly string[],
): TrackingLookup {
  const products = [...new Set(productIds.filter(Boolean))].sort();
  const variants = [...new Set(variantIds.filter(Boolean))].sort();
  const key = products.length
    ? `entity:Product:tracking:${products.join(',')}|${variants.join(',')}`
    : null;
  const flags = useErpResource(key, async (signal) => {
    const [p, v] = await Promise.all([
      fetchEntitiesById('Product', products, signal),
      fetchEntitiesById('ProductVariant', variants, signal),
    ]);
    return new Map([...p, ...v].map((record) => [String(record.id), record]));
  });
  if (!key) return { of: () => UNTRACKED, failed: null };
  const byId = flags.data;
  if (!byId) {
    return {
      of: null,
      failed: flags.error ? (
        <LoadFailed
          what="the serial and batch settings"
          error={flags.error}
          onRetry={flags.reload}
          retryLabel="Retry"
        />
      ) : null,
    };
  }
  return {
    of: (productId, variantId) => {
      const product = byId.get(productId);
      const variant = variantId ? byId.get(variantId) : undefined;
      return {
        serial: flag(product, 'track_serial_numbers') || flag(variant, 'track_serial_numbers'),
        batch: flag(product, 'track_batches') || flag(variant, 'track_batches'),
      };
    },
    failed: null,
  };
}

/** Why a form cannot be sent after the tracking flags failed to load. */
export const TRACKING_UNKNOWN = 'Could not check which items track serial numbers or batches.';

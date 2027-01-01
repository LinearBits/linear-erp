import { callErpFunction } from '@erp-platform/api/client';

export interface ScannedStockTarget {
  readonly productId: string;
  readonly variantId: string;
  readonly label: string;
}

/** Resolves a scanned product or variant barcode for inventory stock screens. */
export async function lookupStockBarcode(code: string): Promise<ScannedStockTarget | null> {
  const trimmed = code.trim();
  if (!trimmed) return null;
  const res = await callErpFunction<{
    readonly matches?: readonly Record<string, unknown>[];
  } | null>('lookupBarcode', { barcode: trimmed, first_match: true });
  const rows = Array.isArray(res?.matches) ? res.matches : [];
  const variant = rows.find((m) => m['entityType'] === 'variant');
  if (variant && typeof variant['product_id'] === 'string') {
    return {
      productId: variant['product_id'],
      variantId: String(variant['entityId'] ?? ''),
      label: String(variant['label'] ?? trimmed),
    };
  }
  const product = rows.find((m) => m['entityType'] === 'product');
  if (product && typeof product['entityId'] === 'string') {
    return {
      productId: product['entityId'],
      variantId: '',
      label: String(product['label'] ?? trimmed),
    };
  }
  return null;
}

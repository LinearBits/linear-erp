import { callErpFunction } from '@erp-platform/api/client';
import { num } from '@erp/kit/salesAnalytics';
import type { AppliedPromotionMatch } from './posApi';

export interface PromotionsEvaluation {
  readonly appliedPromotions: readonly AppliedPromotionMatch[];
  readonly totalDiscount: number;
  /** Per request item, the promotions the server places on it. */
  readonly lineDiscounts: readonly number[];
  /** The promotions a rule of the company's own keeps from this cart, and why; empty for none. */
  readonly leftOut: string;
}

/** Evaluates automatic & coupon-unlocked promotions for the current POS cart. */
export async function evaluateCartPromotions(
  input: {
    readonly customerId?: string | undefined;
    /** `web` for an order from the online page, as checkout checks it. */
    readonly channel?: 'pos' | 'web' | undefined;
    readonly total: number;
    readonly items: readonly {
      readonly productId: string;
      readonly variantId?: string | undefined;
      readonly quantity: number;
      readonly unitPrice: number;
    }[];
    readonly couponCode?: string | undefined;
  },
  signal?: AbortSignal,
): Promise<PromotionsEvaluation> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'applyPromotions',
    {
      channel: input.channel ?? 'pos',
      ...(input.customerId ? { customer_id: input.customerId } : {}),
      total: input.total,
      items: input.items.map((item) => ({
        product_id: item.productId,
        variant_id: item.variantId ?? '',
        quantity: item.quantity,
        unit_price: item.unitPrice,
        line_total: item.quantity * item.unitPrice,
      })),
      coupons: input.couponCode?.trim() ? [input.couponCode.trim()] : [],
    },
    signal,
  );
  const rawPromos = Array.isArray(res?.['applied_promotions'])
    ? (res['applied_promotions'] as Record<string, unknown>[])
    : [];
  const appliedPromotions: AppliedPromotionMatch[] = rawPromos
    .filter((p) => !!p && typeof p === 'object' && typeof p['promotion_id'] === 'string')
    .map((p) => ({
      promotion_id: String(p['promotion_id']),
      promotion_name: String(p['promotion_name'] ?? ''),
      type: String(p['type'] ?? ''),
      discount: num(p['discount']),
      description: typeof p['description'] === 'string' ? p['description'] : undefined,
      ...(input.couponCode?.trim() ? { coupon_code: input.couponCode.trim() } : {}),
    }));
  const lineDiscounts = input.items.map(() => 0);
  for (const p of rawPromos) {
    const shares = Array.isArray(p?.['lines']) ? (p['lines'] as Record<string, unknown>[]) : [];
    for (const share of shares) {
      const at = Number(share?.['index']);
      if (Number.isInteger(at) && at >= 0 && at < lineDiscounts.length) {
        lineDiscounts[at] = (lineDiscounts[at] ?? 0) + num(share['discount']);
      }
    }
  }
  const leftOut = Array.isArray(res?.['left_out'])
    ? (res['left_out'] as Record<string, unknown>[])
    : [];
  return {
    appliedPromotions,
    totalDiscount: num(res?.['total_discount']),
    lineDiscounts,
    leftOut: leftOut.length
      ? `${leftOut.map((p) => p['promotion_name'] || 'Promotion').join(', ')}: ${leftOut[0]?.['reason']}`
      : '',
  };
}

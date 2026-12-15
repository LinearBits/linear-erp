import { localDayStart } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { collectPages } from './paged';

const COUPON_SAMPLE = 200;
export const REDEMPTION_PAGE = 200;
export const REDEMPTION_PAGES = 5;

export function loadCoupons(signal: AbortSignal) {
  return listEntities('Coupon', {
    sort: 'code',
    size: COUPON_SAMPLE,
    fields: [
      'id',
      'code',
      'name',
      'discount_type',
      'discount_value',
      'current_uses',
      'max_uses',
      'min_order_amount',
      'valid_from',
      'valid_to',
      'status',
    ],
    signal,
  });
}

/** Redemptions since `from`, a page at a time up to the cap. */
export function loadRedemptions(from: string, signal: AbortSignal) {
  return collectPages<ErpRecord>(
    (page) =>
      listEntities('CouponRedemption', {
        filter: { created_at: { $gte: localDayStart(from) } },
        sort: '-created_at',
        page,
        size: REDEMPTION_PAGE,
        fields: ['id', 'coupon_id', 'discount_amount', 'released', 'created_at'],
        signal,
      }),
    REDEMPTION_PAGE,
    REDEMPTION_PAGES,
  );
}

import { useEffect, useMemo, useRef } from 'react';
import { pickRecordLabel } from '@erp/kit/entity';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { callErpFunction, getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { cartTotals, type CartDiscount, type CartLine } from './cart';
import {
  currencyDecimals,
  lineTaxRate,
  parseSaleTaxRates,
  roundMoney,
  type SaleTaxRates,
} from './checkout';
import { isGiftCardLine } from './giftCardSale';
import { acceptedTenders, evaluateCartPromotions, loyaltyBalance } from './posApi';
import {
  fetchPosInitData,
  fetchRegisterStockLevels,
  resolvePosRegisterContext,
} from './posRegisterApi';

interface PriceRow {
  readonly final_price?: unknown;
  readonly error?: string | undefined;
}

const asObj = (v: unknown): Record<string, unknown> | null =>
  v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null;

const warehouseIdOf = (ctx: Record<string, unknown> | null | undefined): string => {
  const reg = asObj(ctx?.['register']);
  const id = reg?.['warehouse_id'] ?? ctx?.['warehouse_id'];
  return typeof id === 'string' ? id : '';
};

/** Whether today is inside the coupon's valid_from..valid_to days (the server's whole-day rule). */
function couponValidToday(coupon: Record<string, unknown>): boolean {
  const today = new Date().toLocaleDateString('en-CA');
  const from = typeof coupon['valid_from'] === 'string' ? coupon['valid_from'].slice(0, 10) : '';
  const to = typeof coupon['valid_to'] === 'string' ? coupon['valid_to'].slice(0, 10) : '';
  return (!from || today >= from) && (!to || today <= to);
}

/** The read never reached the server, rather than being refused by it. */
const unreachable = (read: {
  readonly error: string | null;
  readonly errorStatus: number | null;
}) =>
  read.error !== null &&
  (read.errorStatus === null || [408, 502, 503, 504].includes(read.errorStatus));

/** The lines' own discounts at these unit prices. */
function lineDiscountsOf(
  lines: readonly CartLine[],
  units: readonly number[],
  decimals: number,
): number {
  return cartTotals(
    lines.map((line, i) => ({
      quantity: line.quantity,
      unitPrice: units[i] ?? 0,
      taxRate: 0,
      discount: line.discount,
    })),
    null,
    { decimals, pricesIncludeTax: false },
  ).lineDiscounts;
}

/**
 * What the till reads to price the sale in hand: the register's context, the
 * tax rates, the customer and their points/store credit, stock levels, active
 * promotions, the accepted tenders, and the server's price for every line,
 * folded into the cart's totals. A gift card line is priced at the amount it
 * loads: it is not a catalog product, and no promotion or discount touches it.
 * With the server out of reach a line keeps the last price the server gave it
 * here, else its catalog price, so the shop goes on selling (`offlinePrices`);
 * the server prices the sale again when it syncs and holds one that differs.
 */
export function useTillPricing({
  registerId,
  customerId,
  lines,
  cartDiscount,
  couponCode = '',
  companyCurrency,
}: {
  readonly registerId: string;
  readonly customerId: string;
  readonly lines: readonly CartLine[];
  readonly cartDiscount: CartDiscount | null;
  readonly couponCode?: string | undefined;
  readonly companyCurrency: string | undefined;
}) {
  const registerContext = useErpResource(
    registerId ? `pos:register-context:${registerId}` : null,
    async (signal) => {
      const [ctxRes, initRes] = await Promise.allSettled([
        resolvePosRegisterContext(registerId, signal),
        fetchPosInitData(registerId, 'register_only', signal),
      ]);
      if (ctxRes.status === 'rejected' && initRes.status === 'rejected') {
        throw ctxRes.reason instanceof Error
          ? ctxRes.reason
          : new Error('Could not initialize register context.');
      }
      return {
        ctx: ctxRes.status === 'fulfilled' ? ctxRes.value : null,
        init: initRes.status === 'fulfilled' ? initRes.value : null,
      };
    },
  );
  const rates = useErpResource('pos:tax-rates', async (signal) => {
    const parsed = parseSaleTaxRates(await callErpFunction('getSaleTaxRates', {}, signal));
    if (!parsed) throw new Error('The server returned no tax rates.');
    return parsed;
  });
  const bootstrap = useErpBootstrap();
  const loyaltyEnabled = !bootstrap.data || bootstrap.data.enabledModules.has('loyalty');
  const customer = useErpResource(customerId ? `pos:customer:${customerId}` : null, (signal) =>
    getEntity('Customer', customerId, signal),
  );
  const points = useErpResource(
    customerId && loyaltyEnabled ? `pos:loyalty:${customerId}` : null,
    (signal) => loyaltyBalance(customerId, signal),
  );
  const tenders = useErpResource(registerId ? `pos:tenders:${registerId}` : null, (signal) =>
    acceptedTenders(registerId, signal),
  );
  const warehouseId = warehouseIdOf(registerContext.data?.ctx);
  const stock = useErpResource(warehouseId ? `pos:stock:${warehouseId}` : null, async (signal) => {
    try {
      return await fetchRegisterStockLevels(warehouseId, signal);
    } catch {
      return { byProduct: {}, byVariant: {} };
    }
  });
  const catalogLines = useMemo(() => lines.filter((l) => !isGiftCardLine(l)), [lines]);
  const priceKey = catalogLines.length
    ? `pos:prices:${customerId}:${catalogLines.map((l) => `${l.key}x${l.quantity}`).join(',')}`
    : null;
  const prices = useErpResource(priceKey, (signal) =>
    callErpFunction<{ items?: PriceRow[] } | null>(
      'resolveBulkPrices',
      {
        channel: 'pos',
        ...(customerId ? { customer_id: customerId } : {}),
        items: catalogLines.map((l) => ({
          product_id: l.productId,
          variant_id: l.variantId ?? '',
          quantity: l.quantity,
        })),
      },
      signal,
    ),
  );

  const lastPrices = useRef(new Map<string, number>());
  const lastPriceKey = (line: CartLine) =>
    `${customerId}:${line.productId}:${line.variantId ?? ''}`;
  useEffect(() => {
    const rows = prices.data?.items ?? [];
    if (rows.length !== catalogLines.length) return;
    catalogLines.forEach((line, i) => {
      const price = Number(rows[i]?.final_price);
      if (!rows[i]?.error && Number.isFinite(price)) {
        lastPrices.current.set(lastPriceKey(line), price);
      }
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [prices.data]);
  const offlinePrices = !prices.data && unreachable(prices);
  const priceRows = useMemo((): readonly PriceRow[] => {
    if (!offlinePrices) return prices.data?.items ?? [];
    const saved = catalogLines.map(
      (line) => lastPrices.current.get(lastPriceKey(line)) ?? line.listPrice,
    );
    return saved.includes(undefined) ? [] : saved.map((price) => ({ final_price: price }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [offlinePrices, prices.data, catalogLines, customerId]);
  const reads = [prices, rates, registerContext];
  const readsRef = useRef(reads);
  readsRef.current = reads;
  useEffect(() => {
    const again = () => {
      for (const read of readsRef.current) if (read.error) read.reload();
    };
    window.addEventListener('online', again);
    return () => window.removeEventListener('online', again);
  }, []);

  const taxRates: SaleTaxRates | undefined = rates.data;
  const currency = taxRates?.currency || companyCurrency || '';
  const decimals = currencyDecimals(currency);
  const exempt = customer.data?.['tax_exempt'] === true;
  const rawCredit = Number(customer.data?.['store_credit_balance'] ?? 0);
  const storeCreditBalance =
    customerId && Number.isFinite(rawCredit) && rawCredit > 0 ? rawCredit : 0;
  const loyalty =
    customerId && points.data?.status === 'active'
      ? {
          points: points.data.points,
          tier: points.data.tier,
          rate: points.data.redemptionRate,
        }
      : null;

  const resolvedUnits = useMemo(() => {
    const rows = priceRows;
    if (!taxRates || rows.length !== catalogLines.length) return null;
    const nextUnits: number[] = [];
    let row = 0;
    for (const line of lines) {
      if (line.giftCard) {
        nextUnits.push(line.giftCard.amount);
        continue;
      }
      const priced = rows[row] ?? {};
      row += 1;
      let unit = Number(priced.final_price);
      if (priced.error || !Number.isFinite(unit)) {
        return { problem: `${line.name}: ${priced.error ?? 'no price'}` } as const;
      }
      if (line.openPrice !== undefined && line.openPrice > 0 && unit <= 0) {
        unit = line.openPrice;
      }
      if (line.bookingPrice !== undefined) unit = line.bookingPrice;
      const modDelta = (line.modifiers ?? []).reduce(
        (sum, m) => sum + (Number.isFinite(m.priceDelta) ? m.priceDelta : 0),
        0,
      );
      // Not rounded: a pack price (10.00 for 6) splits into a unit finer than
      // the currency, and the server rounds each line, not each unit.
      nextUnits.push(unit + modDelta);
    }
    return { units: nextUnits } as const;
  }, [priceRows, taxRates, lines, catalogLines.length]);

  /** The goods, at their resolved unit prices: promotions and coupons never see gift card value. */
  const goods = useMemo(() => {
    if (!resolvedUnits || 'problem' in resolvedUnits) return null;
    const out: { line: CartLine; unit: number; at: number }[] = [];
    lines.forEach((line, i) => {
      if (!line.giftCard) out.push({ line, unit: resolvedUnits.units[i] ?? 0, at: i });
    });
    return out;
  }, [resolvedUnits, lines]);
  const promoSubtotal = useMemo(
    () => (goods ?? []).reduce((sum, g) => sum + g.line.quantity * g.unit, 0),
    [goods],
  );

  const trimmedCoupon = couponCode.trim();
  const promoKey =
    goods && goods.length > 0
      ? `pos:promos:${customerId}:${trimmedCoupon}:${goods
          .map(
            ({ line: l, unit }) =>
              `${l.key}x${l.quantity}@${unit}${l.discount ? `-${l.discount.kind}${l.discount.value}` : ''}`,
          )
          .join(',')}`
      : null;
  const promos = useErpResource(promoKey, async (signal) => {
    if (!goods) {
      return {
        appliedPromotions: [],
        totalDiscount: 0,
        lineDiscounts: [] as readonly number[],
        standaloneCouponDiscount: 0,
        problem: null as string | null,
      };
    }
    try {
      const res = await evaluateCartPromotions(
        {
          customerId: customerId || undefined,
          total: promoSubtotal,
          couponCode: trimmedCoupon || undefined,
          items: goods.map(({ line: l, unit }) => ({
            productId: l.productId,
            variantId: l.variantId,
            quantity: l.quantity,
            unitPrice: unit,
          })),
        },
        signal,
      );
      if (trimmedCoupon && res.totalDiscount <= 0 && res.appliedPromotions.length === 0) {
        const couponPage = await listEntities('Coupon', {
          filter: { code: trimmedCoupon },
          size: 5,
          signal,
        }).catch(() => null);
        const match = (couponPage?.items ?? []).find(
          (c) =>
            !c['archived'] &&
            String(c['status'] ?? '').toLowerCase() === 'active' &&
            couponValidToday(c) &&
            String(c['code'] ?? '')
              .trim()
              .toLowerCase() === trimmedCoupon.toLowerCase(),
        );
        if (match) {
          const minOrder = Number(match['min_order_amount'] ?? 0);
          if (minOrder > 0 && promoSubtotal < minOrder) {
            return {
              ...res,
              standaloneCouponDiscount: 0,
              problem: `Coupon "${trimmedCoupon}" requires a minimum order of ${minOrder}.`,
            };
          }
          // As the server applies it: on the subtotal after the lines' own discounts.
          const base = Math.max(
            0,
            promoSubtotal -
              lineDiscountsOf(
                goods.map((g) => g.line),
                goods.map((g) => g.unit),
                decimals,
              ),
          );
          const dType = String(match['discount_type'] ?? '').toLowerCase();
          const dVal = Number(match['discount_value'] ?? 0);
          const rawOff =
            dType === 'percentage' || dType === 'percent'
              ? (base * Math.min(100, Math.max(0, dVal))) / 100
              : Math.max(0, dVal);
          const standalone = Math.min(base, roundMoney(rawOff, decimals));
          if (standalone > 0) {
            return {
              appliedPromotions: [],
              totalDiscount: standalone,
              lineDiscounts: [] as readonly number[],
              standaloneCouponDiscount: standalone,
              problem: null as string | null,
            };
          }
        }
        return {
          ...res,
          standaloneCouponDiscount: 0,
          problem: `Coupon "${trimmedCoupon}" does not apply to this cart.`,
        };
      }
      return {
        ...res,
        standaloneCouponDiscount: 0,
        problem: null as string | null,
      };
    } catch (err) {
      return {
        appliedPromotions: [],
        totalDiscount: 0,
        lineDiscounts: [] as readonly number[],
        standaloneCouponDiscount: 0,
        problem: trimmedCoupon
          ? err instanceof Error
            ? err.message
            : 'Could not validate coupon.'
          : null,
      };
    }
  });

  const promoDiscount = promos.data?.totalDiscount ?? 0;
  /** Per cart line, the promotions the server places on it (none for a gift card). */
  const promoLines = useMemo(() => {
    const shares = promos.data?.lineDiscounts ?? [];
    const out = lines.map(() => 0);
    if (!goods || shares.length !== goods.length) return out;
    goods.forEach((g, k) => {
      out[g.at] = shares[k] ?? 0;
    });
    return out;
  }, [promos.data, goods, lines]);
  const priced = useMemo(() => {
    if (!taxRates || !resolvedUnits) return null;
    if ('problem' in resolvedUnits) return resolvedUnits;
    const totals = cartTotals(
      lines.map((line, i) => ({
        quantity: line.quantity,
        unitPrice: resolvedUnits.units[i] ?? 0,
        taxRate: lineTaxRate(line.tax, taxRates, exempt),
        discount: line.discount,
        discountable: !line.giftCard,
        promotion: promoLines[i] ?? 0,
      })),
      cartDiscount,
      { decimals, pricesIncludeTax: taxRates.pricesIncludeTax, promoDiscount },
    );
    return { units: resolvedUnits.units, totals } as const;
  }, [taxRates, resolvedUnits, lines, exempt, decimals, cartDiscount, promoDiscount, promoLines]);
  const totals = priced && 'totals' in priced ? priced.totals : null;
  const units = useMemo(() => (priced && 'units' in priced ? priced.units : []), [priced]);
  const appliedPromotions = promos.data?.appliedPromotions ?? [];
  const couponMatch = appliedPromotions.find((p) => p.coupon_code);
  const couponDiscount =
    promos.data?.standaloneCouponDiscount || (couponMatch ? couponMatch.discount : 0);
  const problem =
    (rates.data && unreachable(rates) ? null : rates.error) ??
    (totals && unreachable(prices) ? null : prices.error) ??
    (registerContext.data && unreachable(registerContext) ? null : registerContext.error) ??
    (priced && 'problem' in priced ? priced.problem : null);

  return {
    registerContext,
    rates,
    prices,
    tenders,
    warehouseId,
    stockByProduct: stock.data?.byProduct ?? {},
    stockByVariant: stock.data?.byVariant ?? {},
    customerName: customerId && customer.data ? pickRecordLabel(customer.data) : '',
    storeCreditBalance,
    taxRates,
    currency,
    decimals,
    exempt,
    loyalty,
    appliedPromotions,
    promoDiscount,
    couponDiscount,
    promoProblem: promos.data?.problem ?? null,
    /** Promotions are being read for the cart in hand: paying now would leave them off. */
    promotionsLoading: promos.loading,
    reloadPromotions: promos.reload,
    totals,
    units,
    problem,
    /** The cart is priced from what the till last knew: the server could not be reached. */
    offlinePrices: offlinePrices && totals !== null,
  };
}

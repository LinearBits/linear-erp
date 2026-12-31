import { useEffect, useMemo, useRef } from 'react';
import { pickRecordLabel } from '@erp/kit/entity';
import { useErpBootstrap, useErpCompany } from '@erp/hooks/useErpSession';
import { companyTimeZone } from '@erp/kit/days';
import { businessDay } from './endOfDay';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { reachedTier } from './packTiers';
import { cartTotals, type CartDiscount, type CartLine, type CartTotals } from './cart';
import { evaluateCartPromotions } from './cartPromotions';
import {
  currencyDecimals,
  lineTaxRate,
  parseSaleTaxRates,
  roundMoney,
  type SaleTaxRates,
} from './checkout';
import { isGiftCardLine } from './giftCardSale';
import { acceptedTenders, loyaltyBalance } from './posApi';
import { fetchPosInitData, resolvePosRegisterContext } from './posRegisterApi';
import { tillAccount } from './tillMethods';
import type { ServiceChargeRule } from './tableService';
import { useRegisterStock } from './useRegisterStock';

const NO_PRODUCTS: readonly string[] = [];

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

/** Whether today is inside the coupon's valid_from..valid_to days in the company's time zone (the server's whole-day rule). */
export function couponValidToday(coupon: Record<string, unknown>, timeZone?: string): boolean {
  const today = businessDay(new Date(), timeZone ?? companyTimeZone());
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

/**
 * What one unit of the line sells at, given its catalog price for this customer.
 * Not rounded: a pack price (10.00 for 6) splits into a unit finer than the
 * currency, and the server rounds each line, not each unit.
 */
function unitPriceOf(line: CartLine, catalogPrice: number): number {
  let unit = catalogPrice;
  if (line.openPrice !== undefined && line.openPrice > 0 && unit <= 0) unit = line.openPrice;
  if (line.bookingPrice !== undefined) unit = line.bookingPrice;
  const modifiers = (line.modifiers ?? []).reduce(
    (sum, m) => sum + (Number.isFinite(m.priceDelta) ? m.priceDelta : 0),
    0,
  );
  return unit + modifiers;
}

/** What to show for a cart the server is still pricing; never what to charge for it. */
export interface PriceEstimate {
  /** Per cart line; undefined for a product with no price known here yet. */
  readonly units: readonly (number | undefined)[];
  /** Null when a line has no known price. */
  readonly totals: CartTotals | null;
}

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
 * While a changed cart is priced, `estimate` holds its figures at those same
 * last known prices, to look at; only `totals` and `units` are ever charged.
 */
export function useTillPricing({
  registerId,
  customerId,
  lines,
  cartDiscount,
  couponCode = '',
  onlineOrder = false,
  serviceCharge = null,
  companyCurrency,
  shownProducts = NO_PRODUCTS,
}: {
  readonly registerId: string;
  readonly customerId: string;
  readonly lines: readonly CartLine[];
  readonly cartDiscount: CartDiscount | null;
  readonly couponCode?: string | undefined;
  /** The cart came from the online page, which a rule on promotions may treat on its own. */
  readonly onlineOrder?: boolean | undefined;
  /** What this order's type adds (`serviceChargeOn`). */
  readonly serviceCharge?: ServiceChargeRule | null | undefined;
  readonly companyCurrency: string | undefined;
  /** The products on screen, whose stock is read along with the cart's. */
  readonly shownProducts?: readonly string[] | undefined;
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
  const companyZone = useErpCompany()?.timezone;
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
  const catalogLines = useMemo(() => lines.filter((l) => !isGiftCardLine(l)), [lines]);
  const cartProducts = useMemo(() => catalogLines.map((l) => l.productId), [catalogLines]);
  const stock = useRegisterStock(warehouseId, shownProducts, cartProducts);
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

  const priceCurrency = rates.data?.currency || companyCurrency || '';
  const lastPrices = useRef(new Map<string, number>());
  useEffect(() => {
    lastPrices.current.clear();
  }, [registerId, priceCurrency]);
  const lastPriceKey = (line: CartLine) =>
    `${registerId}:${priceCurrency}:${customerId}:${line.productId}:${line.variantId ?? ''}:${reachedTier(line.packTiers, line.quantity)?.units ?? ''}`;
  const lastKnownPrice = (line: CartLine): number | undefined => {
    const tier = reachedTier(line.packTiers, line.quantity);
    return (
      lastPrices.current.get(lastPriceKey(line)) ??
      (tier ? tier.price / tier.units : line.listPrice)
    );
  };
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
  }, [prices.data, registerId, priceCurrency]);
  const offlinePrices = !prices.data && unreachable(prices);
  const priceRows = useMemo((): readonly PriceRow[] => {
    if (!offlinePrices) return prices.data?.items ?? [];
    const saved = catalogLines.map(lastKnownPrice);
    return saved.includes(undefined) ? [] : saved.map((price) => ({ final_price: price }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [offlinePrices, prices.data, catalogLines, customerId, registerId, priceCurrency]);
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
  const chargePct = serviceCharge?.pct ?? 0;
  const chargeTaxed = serviceCharge?.taxed === true;
  const orderCharge = useMemo(
    () =>
      chargePct > 0 && taxRates
        ? { pct: chargePct, taxRate: chargeTaxed ? lineTaxRate(null, taxRates, exempt) : 0 }
        : null,
    [chargePct, chargeTaxed, taxRates, exempt],
  );
  const rawCredit = Number(customer.data?.['store_credit_balance'] ?? 0);
  const storeCreditBalance =
    customerId && Number.isFinite(rawCredit) && rawCredit > 0 ? rawCredit : 0;
  const account = customerId
    ? tillAccount(customer.data, decimals, tenders.data?.creditRule)
    : null;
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
      const catalogPrice = Number(priced.final_price);
      if (priced.error || !Number.isFinite(catalogPrice)) {
        return { problem: `${line.name}: ${priced.error ?? 'no price'}` } as const;
      }
      nextUnits.push(unitPriceOf(line, catalogPrice));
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
      ? `pos:promos:${onlineOrder ? 'web' : 'pos'}:${customerId}:${trimmedCoupon}:${goods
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
          channel: onlineOrder ? 'web' : 'pos',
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
          filter: { code: trimmedCoupon.toUpperCase() },
          size: 5,
          signal,
        });
        const match = couponPage.items.find(
          (c) =>
            !c['archived'] &&
            String(c['status'] ?? '').toLowerCase() === 'active' &&
            couponValidToday(c, companyZone) &&
            String(c['code'] ?? '')
              .trim()
              .toLowerCase() === trimmedCoupon.toLowerCase(),
        );
        if (match) {
          const maxUses = Number(match['max_uses'] ?? 0);
          if (maxUses > 0 && Number(match['current_uses'] ?? 0) >= maxUses) {
            return { ...res, standaloneCouponDiscount: 0, problem: `Coupon "${trimmedCoupon}" has reached its usage limit.` };
          }
          if (Number(match['max_uses_per_customer'] ?? 0) > 0 && !customerId) {
            return { ...res, standaloneCouponDiscount: 0, problem: `Coupon "${trimmedCoupon}" is limited per customer; add the customer to the sale.` };
          }
          const minOrder = Number(match['min_order_amount'] ?? 0);
          if (minOrder > 0 && promoSubtotal < minOrder) {
            return {
              ...res,
              standaloneCouponDiscount: 0,
              problem: `Coupon "${trimmedCoupon}" requires a minimum order of ${formatMoney(minOrder, companyCurrency)}.`,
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
              problem: res.leftOut || null,
            };
          }
        }
        return {
          ...res,
          standaloneCouponDiscount: 0,
          problem: res.leftOut || `Coupon "${trimmedCoupon}" does not apply to this cart.`,
        };
      }
      return {
        ...res,
        standaloneCouponDiscount: 0,
        problem: res.leftOut || null,
      };
    } catch (err) {
      return {
        appliedPromotions: [],
        totalDiscount: 0,
        lineDiscounts: [] as readonly number[],
        standaloneCouponDiscount: 0,
        problem:
          err instanceof Error
            ? err.message
            : trimmedCoupon
              ? 'Could not validate coupon.'
              : 'Could not check promotions.',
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
      {
        decimals,
        pricesIncludeTax: taxRates.pricesIncludeTax,
        promoDiscount,
        serviceCharge: orderCharge,
      },
    );
    return { units: resolvedUnits.units, totals } as const;
  }, [
    taxRates,
    resolvedUnits,
    lines,
    exempt,
    decimals,
    cartDiscount,
    promoDiscount,
    promoLines,
    orderCharge,
  ]);
  const totals = priced && 'totals' in priced ? priced.totals : null;
  const units = useMemo(() => (priced && 'units' in priced ? priced.units : []), [priced]);

  const promoLineSig = (line: CartLine, unit: number | undefined) =>
    `${line.key}x${line.quantity}@${unit ?? ''}${line.discount ? `-${line.discount.kind}${line.discount.value}` : ''}`;
  const lastPromo = useRef<{
    readonly customerId: string;
    readonly coupon: string;
    readonly onlineOrder: boolean;
    readonly discount: number;
    readonly lineSigs: readonly string[];
  } | null>(null);
  useEffect(() => {
    if (promos.data) {
      const answered = resolvedUnits && 'units' in resolvedUnits ? resolvedUnits.units : [];
      lastPromo.current = {
        customerId,
        coupon: trimmedCoupon,
        onlineOrder,
        discount: promos.data.totalDiscount,
        lineSigs: lines.map((line, i) => promoLineSig(line, answered[i])),
      };
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [promos.data]);
  const unsettled =
    lines.length > 0 &&
    ((prices.loading && !prices.data) || (promos.loading && !promos.data)) &&
    !(priced && 'problem' in priced);
  const estimate = useMemo((): PriceEstimate | null => {
    if (!unsettled || !taxRates) return null;
    const answered = resolvedUnits && 'units' in resolvedUnits ? resolvedUnits.units : null;
    const known = lines.map((line, i) => {
      if (line.giftCard) return line.giftCard.amount;
      const settled = answered?.[i];
      if (settled !== undefined) return settled;
      const saved = lastKnownPrice(line);
      return saved === undefined ? undefined : unitPriceOf(line, saved);
    });
    if (known.includes(undefined)) return { units: known, totals: null };
    const promo = lastPromo.current;
    const currentSigs = new Set(lines.map((line, i) => promoLineSig(line, known[i])));
    const promoHolds =
      promo !== null &&
      promo.customerId === customerId &&
      promo.coupon === trimmedCoupon &&
      promo.onlineOrder === onlineOrder &&
      promo.lineSigs.every((sig) => currentSigs.has(sig));
    return {
      units: known,
      totals: cartTotals(
        lines.map((line, i) => ({
          quantity: line.quantity,
          unitPrice: known[i] ?? 0,
          taxRate: lineTaxRate(line.tax, taxRates, exempt),
          discount: line.discount,
          discountable: !line.giftCard,
        })),
        cartDiscount,
        {
          decimals,
          pricesIncludeTax: taxRates.pricesIncludeTax,
          promoDiscount: promoHolds ? promo.discount : 0,
          serviceCharge: orderCharge,
        },
      ),
    };
  }, [
    unsettled,
    taxRates,
    resolvedUnits,
    lines,
    exempt,
    decimals,
    cartDiscount,
    customerId,
    trimmedCoupon,
    onlineOrder,
    orderCharge,
  ]);
  const appliedPromotions = promos.data?.appliedPromotions ?? [];
  const couponMatch = appliedPromotions.find((p) => p.coupon_code);
  const couponDiscount =
    promos.data?.standaloneCouponDiscount || (couponMatch ? couponMatch.discount : 0);
  const problem =
    (rates.data && unreachable(rates) ? null : rates.error) ??
    (totals && unreachable(prices) ? null : prices.error) ??
    (registerContext.data && unreachable(registerContext) ? null : registerContext.error) ??
    (customerId && !(customer.data && unreachable(customer)) ? customer.error : null) ??
    (customerId && loyaltyEnabled && !(points.data && unreachable(points))
      ? points.error
      : null) ??
    (priced && 'problem' in priced ? priced.problem : null);

  return {
    registerContext,
    rates,
    prices,
    tenders,
    warehouseId,
    stockByProduct: stock.byProduct,
    stockByVariant: stock.byVariant,
    stockOf: stock.stockOf,
    customerName: customerId && customer.data ? pickRecordLabel(customer.data) : '',
    storeCreditBalance,
    /** What the customer owes and may still charge, or null when they may not buy on account. */
    account,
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
    /** The cart's figures at the last known prices while the server prices it; null once it has. */
    estimate,
    problem,
    /** The cart is priced from what the till last knew: the server could not be reached. */
    offlinePrices: offlinePrices && totals !== null,
  };
}

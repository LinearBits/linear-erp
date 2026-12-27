import { parseAmount } from './checkout';
import { isReferenced, pointsValue, REFERENCE_MISSING, type TenderEntry } from './tender';
import { paysTheRest, type Method } from './tillMethods';

export interface NextTenderParams {
  readonly method: Method;
  readonly amount: string;
  readonly reference: string;
  readonly points: string;
  readonly decimals: number;
  readonly suggested: number;
  readonly left: number;
  readonly leftForStored: number;
  readonly creditRemaining: number;
  readonly storeCreditBalance: number;
  readonly exchangeRemaining: number;
  readonly exchangeCredit: {
    readonly amount: number;
    readonly returnId: string;
    readonly originalSaleId: string;
  } | null;
  readonly accountRemaining: number | null;
  readonly accountLeft: number | null;
  readonly loyalty: { readonly points: number; readonly rate: number } | null;
  readonly pointsUsed: number;
  readonly maxPoints: number;
  readonly money: (n: number) => string;
  readonly nextId: () => string;
}

export function buildNextTenderEntry(
  p: NextTenderParams,
):
  | { readonly ok: true; readonly entry: TenderEntry }
  | { readonly ok: false; readonly problem: string } {
  if (p.method === 'loyalty') {
    const n = Math.floor(Number(p.points || p.maxPoints));
    if (!p.loyalty || !(n > 0)) return { ok: false, problem: 'Enter how many points to redeem.' };
    if (n > p.loyalty.points - p.pointsUsed) {
      return { ok: false, problem: 'The customer has fewer points.' };
    }
    return {
      ok: true,
      entry: {
        id: p.nextId(),
        method: 'loyalty',
        points: n,
        amount: pointsValue(n, p.loyalty.rate, p.decimals),
      },
    };
  }
  if (p.method === 'account_credit' && p.accountRemaining !== null && p.accountRemaining <= 0) {
    return { ok: false, problem: 'This customer has used all of their credit limit.' };
  }
  const value = p.amount.trim() === '' ? p.suggested : parseAmount(p.amount, p.decimals);
  if (value === null || value <= 0) {
    return { ok: false, problem: 'Enter an amount above zero.' };
  }
  if (p.method === 'store_credit') {
    if (value > p.creditRemaining) {
      return {
        ok: false,
        problem: `Store credit has only ${p.money(p.creditRemaining)} available.`,
      };
    }
    if (value > p.leftForStored) {
      return { ok: false, problem: `Store credit can take at most ${p.money(p.leftForStored)}.` };
    }
    return {
      ok: true,
      entry: {
        id: p.nextId(),
        method: 'store_credit',
        amount: value,
        balance: p.storeCreditBalance,
      },
    };
  }
  if (p.method === 'exchange_credit' && p.exchangeCredit) {
    if (value > p.exchangeRemaining) {
      return {
        ok: false,
        problem: `Exchange credit has only ${p.money(p.exchangeRemaining)} available.`,
      };
    }
    if (value > p.leftForStored) {
      return {
        ok: false,
        problem: `Exchange credit can take at most ${p.money(p.leftForStored)}.`,
      };
    }
    return {
      ok: true,
      entry: {
        id: p.nextId(),
        method: 'exchange_credit',
        amount: value,
        balance: p.exchangeCredit.amount,
        returnId: p.exchangeCredit.returnId,
        originalSaleId: p.exchangeCredit.originalSaleId,
      },
    };
  }
  if (p.method === 'card') {
    if (value > p.left)
      return { ok: false, problem: `A card can take at most ${p.money(p.left)}.` };
    return {
      ok: true,
      entry: { id: p.nextId(), method: 'card', amount: value, reference: p.reference },
    };
  }
  if (p.method === 'account_credit') {
    if (p.accountRemaining !== null && value > p.accountRemaining) {
      return {
        ok: false,
        problem: `The credit limit leaves only ${p.money(p.accountRemaining)}.`,
      };
    }
    if (value > p.leftForStored) {
      return { ok: false, problem: `The account can take at most ${p.money(p.leftForStored)}.` };
    }
    return {
      ok: true,
      entry: { id: p.nextId(), method: p.method, amount: value, balance: p.accountLeft },
    };
  }
  if (isReferenced(p.method)) {
    if (!p.reference.trim()) return { ok: false, problem: REFERENCE_MISSING[p.method] };
    if (value > p.left) {
      return { ok: false, problem: `This payment can take at most ${p.money(p.left)}.` };
    }
    return {
      ok: true,
      entry: { id: p.nextId(), method: p.method, amount: value, reference: p.reference },
    };
  }
  return { ok: true, entry: { id: p.nextId(), method: 'cash', amount: value } };
}

export function buildImplicitFinalTender({
  method,
  amount,
  reference,
  suggested,
  left,
  decimals,
  accountRemaining,
}: {
  readonly method: Method;
  readonly amount: string;
  readonly reference: string;
  readonly suggested: number;
  readonly left: number;
  readonly decimals: number;
  readonly accountRemaining: number | null;
}): TenderEntry | null {
  const typedAmount = amount.trim() === '' ? suggested : parseAmount(amount, decimals);
  if (!paysTheRest(method) || left <= 0 || typedAmount === null || typedAmount <= 0) {
    return null;
  }
  if (method === 'card' || isReferenced(method)) {
    return { id: 'last', method, amount: typedAmount, reference };
  }
  if (method === 'account_credit') {
    return { id: 'last', method, amount: typedAmount, balance: accountRemaining };
  }
  return { id: 'last', method: 'cash', amount: typedAmount };
}

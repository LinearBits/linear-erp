/**
 * Expenses on a board and by category. An expense moves only through its
 * lifecycle functions: submitted for approval, approved (booked as owed),
 * rejected with a reason, and paid; the board offers exactly those moves.
 */

export interface ExpenseRow {
  readonly id: string;
  readonly description: string;
  readonly category: string;
  readonly amount: number;
  readonly date: string;
  readonly status: string;
  readonly rejectionReason: string;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export function readExpenses(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): ExpenseRow[] {
  return (items ?? [])
    .filter((e) => typeof e['id'] === 'string')
    .map((e) => {
      const n = Number(e['amount']);
      return {
        id: String(e['id']),
        description: text(e['description']),
        category: text(e['category']) || 'other',
        amount: Number.isFinite(n) ? n : 0,
        date: text(e['expense_date']).slice(0, 10),
        status: text(e['status']).toLowerCase() || 'draft',
        rejectionReason: text(e['rejection_reason']),
      };
    });
}

export type ExpenseMove = {
  readonly fn: 'submitExpenseForApproval' | 'approveExpense' | 'rejectExpense' | 'reimburseExpense';
  /** `expense:update` to submit, `expense:approve` for the rest. */
  readonly permission: string;
  readonly needsReason: boolean;
  readonly done: string;
};

const MOVES: Readonly<Record<string, Readonly<Record<string, ExpenseMove>>>> = {
  draft: {
    pending: {
      fn: 'submitExpenseForApproval',
      permission: 'expense:update',
      needsReason: false,
      done: 'Expense submitted',
    },
  },
  rejected: {
    pending: {
      fn: 'submitExpenseForApproval',
      permission: 'expense:update',
      needsReason: false,
      done: 'Expense submitted again',
    },
  },
  pending: {
    approved: {
      fn: 'approveExpense',
      permission: 'expense:approve',
      needsReason: false,
      done: 'Expense approved',
    },
    rejected: {
      fn: 'rejectExpense',
      permission: 'expense:approve',
      needsReason: true,
      done: 'Expense rejected',
    },
  },
  approved: {
    paid: {
      fn: 'reimburseExpense',
      permission: 'expense:approve',
      needsReason: false,
      done: 'Expense paid',
    },
  },
};

/** The lifecycle step that moves an expense between two board columns, if there is one. */
export function expenseMove(from: string, to: string): ExpenseMove | null {
  return MOVES[from]?.[to] ?? null;
}

export interface CategoryTotal {
  readonly category: string;
  readonly amount: number;
  readonly count: number;
}

/**
 * Booked spend per category over a period: approved and paid expenses dated
 * in it, largest first.
 */
export function categoryTotals(
  expenses: readonly ExpenseRow[],
  from: string,
  to: string,
  decimals = 2,
): CategoryTotal[] {
  const scale = 10 ** decimals;
  const totals = new Map<string, { amount: number; count: number }>();
  for (const e of expenses) {
    if (e.status !== 'approved' && e.status !== 'paid') continue;
    if (!e.date || e.date < from || e.date > to) continue;
    const t = totals.get(e.category) ?? { amount: 0, count: 0 };
    t.amount += e.amount;
    t.count += 1;
    totals.set(e.category, t);
  }
  return [...totals.entries()]
    .map(([category, t]) => ({
      category,
      amount: Math.round(t.amount * scale) / scale,
      count: t.count,
    }))
    .sort((a, b) => b.amount - a.amount || a.category.localeCompare(b.category));
}

/** What a record keeps in `raw_payload`, which comes as an object or as JSON text. */
export function rawPayload(record: object | undefined): Readonly<Record<string, unknown>> {
  let payload: unknown = (record as Readonly<Record<string, unknown>> | undefined)?.['raw_payload'];
  if (typeof payload === 'string') {
    try {
      payload = JSON.parse(payload);
    } catch {
      return {};
    }
  }
  return payload && typeof payload === 'object' ? (payload as Record<string, unknown>) : {};
}

/** Receipt files kept on an expense (`raw_payload.receipt_urls`). */
export function receiptUrls(record: Readonly<Record<string, unknown>> | undefined): string[] {
  const urls = rawPayload(record)['receipt_urls'];
  if (!Array.isArray(urls)) return [];
  return urls.filter(
    (u): u is string => typeof u === 'string' && /^(https?:\/\/|\/(?!\/))/i.test(u.trim()),
  );
}

export function isImageUrl(url: string): boolean {
  return /\.(png|jpe?g|gif|webp|avif|bmp|svg)(\?|#|$)/i.test(url);
}

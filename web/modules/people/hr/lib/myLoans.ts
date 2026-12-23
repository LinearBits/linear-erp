import { dayOfInstant, isoDayOf } from '@erp/kit/days';
import { list, num, obj, text } from './raw';

export interface MyLoan {
  readonly id: string;
  readonly kind: 'advance' | 'loan';
  readonly status: string;
  readonly principal: number;
  readonly outstanding: number;
  readonly monthly: number;
  /** The next deduction payroll takes; '' when none waits. */
  readonly nextDate: string;
  readonly nextAmount: number;
  readonly asked: string;
  readonly reason: string;
  readonly note: string;
}

export interface MyLoans {
  /** The company takes requests from staff. */
  readonly canRequest: boolean;
  readonly currency: string;
  readonly loans: readonly MyLoan[];
}

/** `getMyLoans`: the caller's own advances and loans, newest first. */
export function readMyLoans(payload: unknown): MyLoans {
  const root = obj(payload);
  return {
    canRequest: root?.['can_request'] === true,
    currency: text(root?.['currency']),
    loans: list(root?.['loans']).flatMap((loan) => {
      const id = text(loan['id']);
      if (!id) return [];
      return [
        {
          id,
          kind: loan['kind'] === 'loan' ? ('loan' as const) : ('advance' as const),
          status: text(loan['status']),
          principal: num(loan['principal']),
          outstanding: num(loan['outstanding']),
          monthly: num(loan['installment_amount']),
          nextDate: isoDayOf(loan['next_deduction_date']) ?? '',
          nextAmount: num(loan['next_deduction_amount']),
          asked: dayOfInstant(loan['created_at']) ?? '',
          reason: text(loan['reason']),
          note: text(loan['decision_note']),
        },
      ];
    }),
  };
}

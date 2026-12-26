import type { ErpRecord } from '@erp/kit/entity';
import type { JournalHeader } from '../components/JournalParts';
import { emptyLine, type JournalLineDraft } from './journalDraft';

export interface JournalStarterPreset {
  readonly id: string;
  readonly label: string;
  readonly description: string;
  readonly journalType: 'general' | 'adjustment';
  readonly headerMemo: string;
  /** Asks for a total and a number of months, and repeats the journal over them. */
  readonly spread?: true;
  readonly debitLine: {
    readonly subtypes: readonly string[];
    readonly fallbackType: string;
    readonly memo: string;
  };
  readonly creditLine: {
    readonly subtypes: readonly string[];
    readonly fallbackType: string;
    readonly memo: string;
  };
}

export const JOURNAL_STARTER_PRESETS: readonly JournalStarterPreset[] = [
  {
    id: 'accrued-expense',
    label: 'Accrued Expense',
    description: 'Accrue an incurred operating expense before the supplier invoice arrives.',
    journalType: 'adjustment',
    headerMemo: 'Period-end accrued operating expense',
    debitLine: {
      subtypes: ['operating_expense', 'general_expense', 'utilities_expense'],
      fallbackType: 'expense',
      memo: 'Accrued expense for the period',
    },
    creditLine: {
      subtypes: ['current_liability', 'accounts_payable'],
      fallbackType: 'liability',
      memo: 'Accrued liability payable',
    },
  },
  {
    id: 'prepaid-amortization',
    label: 'Prepaid Amortization',
    description: 'Recognize one period’s portion of prepaid rent, insurance, or subscriptions.',
    journalType: 'adjustment',
    headerMemo: 'Monthly prepaid expense amortization',
    debitLine: {
      subtypes: ['rent_expense', 'operating_expense', 'general_expense'],
      fallbackType: 'expense',
      memo: 'Amortized prepaid expense',
    },
    creditLine: {
      subtypes: ['prepaid_expense'],
      fallbackType: 'asset',
      memo: 'Release from prepaid expenses',
    },
  },
  {
    id: 'spread-prepaid',
    label: 'Spread a Prepaid',
    description: 'Expense a cost paid up front in equal monthly parts, one journal a month.',
    journalType: 'adjustment',
    headerMemo: 'Monthly part of a prepaid cost',
    spread: true,
    debitLine: {
      subtypes: ['operating_expense', 'rent_expense', 'general_expense'],
      fallbackType: 'expense',
      memo: 'This month’s part of the prepaid cost',
    },
    creditLine: {
      subtypes: ['prepaid_expense'],
      fallbackType: 'asset',
      memo: 'Release from prepaid expenses',
    },
  },
  {
    id: 'depreciation-entry',
    label: 'Depreciation Entry',
    description: 'Book periodic fixed-asset depreciation against accumulated depreciation.',
    journalType: 'adjustment',
    headerMemo: 'Monthly fixed-asset depreciation',
    debitLine: {
      subtypes: ['depreciation_expense'],
      fallbackType: 'expense',
      memo: 'Depreciation charge for period',
    },
    creditLine: {
      subtypes: ['accumulated_depreciation', 'fixed_asset'],
      fallbackType: 'asset',
      memo: 'Accumulated depreciation',
    },
  },
  {
    id: 'bank-fee-interest',
    label: 'Bank Fee / Interest',
    description: 'Record bank service charges deducted directly from a cash or bank account.',
    journalType: 'general',
    headerMemo: 'Monthly bank service charges',
    debitLine: {
      subtypes: ['general_expense', 'other_expense', 'operating_expense'],
      fallbackType: 'expense',
      memo: 'Bank service charges',
    },
    creditLine: {
      subtypes: ['cash'],
      fallbackType: 'asset',
      memo: 'Deducted from bank account',
    },
  },
];

function matchAccountId(
  accounts: readonly ErpRecord[],
  subtypes: readonly string[],
  fallbackType: string,
  excludeId?: string,
): string {
  const active = accounts.filter(
    (a) => a['is_active'] !== false && typeof a['id'] === 'string' && a['id'] !== excludeId,
  );
  for (const sub of subtypes) {
    const hit = active.find(
      (a) => String(a['account_subtype'] ?? '').toLowerCase() === sub.toLowerCase(),
    );
    if (hit && typeof hit['id'] === 'string') return hit['id'];
  }
  const byType = active.find(
    (a) => String(a['account_type'] ?? '').toLowerCase() === fallbackType.toLowerCase(),
  );
  return typeof byType?.['id'] === 'string' ? byType['id'] : '';
}

export function applyJournalPreset(
  preset: JournalStarterPreset,
  currentHeader: JournalHeader,
  accounts: readonly ErpRecord[],
): { readonly header: JournalHeader; readonly lines: JournalLineDraft[] } {
  const debitAccount = matchAccountId(
    accounts,
    preset.debitLine.subtypes,
    preset.debitLine.fallbackType,
  );
  const creditAccount = matchAccountId(
    accounts,
    preset.creditLine.subtypes,
    preset.creditLine.fallbackType,
    debitAccount || undefined,
  );
  return {
    header: {
      ...currentHeader,
      type: preset.journalType,
      description: preset.headerMemo,
    },
    lines: [
      { ...emptyLine(), account_id: debitAccount, description: preset.debitLine.memo },
      { ...emptyLine(), account_id: creditAccount, description: preset.creditLine.memo },
    ],
  };
}

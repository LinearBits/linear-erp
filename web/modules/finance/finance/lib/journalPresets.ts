import type { DraftTemplate } from '@erp/components/templates/DraftTemplateBar';

/**
 * Manual journals to start from. A line names the kinds of account it is
 * usually booked on (`subtypes`); an account is filled in only when the chart
 * has exactly one of them, and is left to pick otherwise. None holds an amount.
 */

type Side = 'debit' | 'credit';
interface JournalPresetLine {
  readonly side: Side;
  readonly memo: string;
  readonly subtypes?: readonly string[];
}

const debit = (memo: string, ...subtypes: string[]): JournalPresetLine => ({
  side: 'debit',
  memo,
  subtypes,
});
const credit = (memo: string, ...subtypes: string[]): JournalPresetLine => ({
  side: 'credit',
  memo,
  subtypes,
});

const MONTH_END = 'Month end';
const CASH = 'Cash and bank';
const OWNERS = 'Loans and owners';
const CORRECTIONS = 'Corrections';

export const JOURNAL_PRESETS: readonly DraftTemplate[] = [
  {
    id: 'accrued-expense',
    title: 'Accrued expense',
    description: 'A cost of this month whose bill has not arrived yet.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Accrued expense for {{@month}}',
      lines: [
        debit('Cost of the period, bill still to come', 'operating_expense', 'general_expense'),
        credit('Owed to the supplier', 'current_liability'),
      ],
    },
  },
  {
    id: 'accrued-pay',
    title: 'Accrued pay',
    description: 'Days worked this month that are paid next month.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Accrued pay for {{@month}}',
      lines: [
        debit('Pay earned and not paid yet', 'payroll_expense'),
        debit('Employer contributions on it', 'employer_contributions_expense'),
        credit('Owed to employees', 'payroll_payable'),
        credit('Contributions owed', 'employer_contributions_payable'),
      ],
    },
  },
  {
    id: 'prepaid-amortization',
    title: 'Prepaid cost for the month',
    description: 'One month of rent, insurance or a subscription paid up front.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Prepaid cost for {{@month}}',
      lines: [
        debit('This month’s part', 'operating_expense', 'rent_expense', 'general_expense'),
        credit('Release from prepaid expenses', 'prepaid_expense'),
      ],
    },
  },
  {
    id: 'spread-prepaid',
    title: 'Spread a prepaid cost',
    description: 'A cost paid up front in equal monthly parts, one journal a month.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Monthly part of a prepaid cost',
      spread: true,
      lines: [
        debit(
          'This month’s part of the prepaid cost',
          'operating_expense',
          'rent_expense',
          'general_expense',
        ),
        credit('Release from prepaid expenses', 'prepaid_expense'),
      ],
    },
  },
  {
    id: 'depreciation-entry',
    title: 'Depreciation',
    description: 'For assets that are not in the asset register, which books its own.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Depreciation for {{@month}}',
      lines: [
        debit('Depreciation of the period', 'depreciation_expense'),
        credit('Added to accumulated depreciation', 'accumulated_depreciation'),
      ],
    },
  },
  {
    id: 'deferred-income',
    title: 'Income earned from an advance',
    description: 'The part of a payment in advance that you earned this month.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Income earned in {{@month}} from advance payments',
      lines: [
        debit('Release from income received in advance'),
        credit('Earned this month', 'service_revenue'),
      ],
    },
  },
  {
    id: 'unbilled-income',
    title: 'Work done, not billed yet',
    description: 'Income of this month that goes on next month’s invoice.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Unbilled work for {{@month}}',
      lines: [debit('Work done and not invoiced'), credit('Earned this month', 'service_revenue')],
    },
  },
  {
    id: 'income-tax',
    title: 'Income tax set aside',
    description: 'An estimate of the tax on the period’s profit.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Estimated income tax for {{@quarter}}',
      lines: [debit('Income tax expense'), credit('Income tax to pay')],
    },
  },
  {
    id: 'doubtful-debts',
    title: 'Allowance for doubtful debts',
    description: 'What you may not collect. The invoices themselves stay open.',
    category: MONTH_END,
    payload: {
      type: 'adjustment',
      description: 'Allowance for doubtful debts at {{@monthEnd}}',
      lines: [debit('Debts that may not be paid'), credit('Allowance against customer balances')],
    },
  },
  {
    id: 'bank-fee-interest',
    title: 'Bank fee',
    description: 'Charges the bank took from the account.',
    category: CASH,
    payload: {
      type: 'general',
      description: 'Bank charges for {{@month}}',
      lines: [
        debit('Bank charges', 'other_expense', 'general_expense'),
        credit('Taken from the bank account', 'cash'),
      ],
    },
  },
  {
    id: 'interest-received',
    title: 'Interest received',
    description: 'Interest the bank paid into the account.',
    category: CASH,
    payload: {
      type: 'general',
      description: 'Bank interest for {{@month}}',
      lines: [
        debit('Paid into the bank account', 'cash'),
        credit('Interest income', 'other_revenue'),
      ],
    },
  },
  {
    id: 'card-fees',
    title: 'Card processing fees',
    description: 'What the card company kept before paying out.',
    category: CASH,
    payload: {
      type: 'general',
      description: 'Card processing fees for {{@month}}',
      lines: [
        debit('Card processing fees', 'other_expense', 'general_expense'),
        credit('Kept from card payouts', 'card_clearing'),
      ],
    },
  },
  {
    id: 'petty-cash',
    title: 'Petty cash spending',
    description: 'Small receipts paid from the cash box, by kind of cost.',
    category: CASH,
    payload: {
      type: 'general',
      description: 'Petty cash spending in {{@month}}',
      lines: [
        debit('Office supplies'),
        debit('Travel and parking'),
        debit('Food and drinks'),
        credit('Paid from petty cash'),
      ],
    },
  },
  {
    id: 'security-deposit',
    title: 'Security deposit paid',
    description: 'A deposit for rent or equipment that comes back later.',
    category: CASH,
    payload: {
      type: 'general',
      description: 'Security deposit paid',
      lines: [debit('Deposit to get back'), credit('Paid from the bank account', 'cash')],
    },
  },
  {
    id: 'loan-received',
    title: 'Loan received',
    description: 'Borrowed money arriving in the bank, with its fee.',
    category: OWNERS,
    payload: {
      type: 'general',
      description: 'Loan received',
      lines: [
        debit('Paid into the bank account', 'cash'),
        debit('Arrangement fee'),
        credit('Loan to pay back', 'long_term_liability'),
      ],
    },
  },
  {
    id: 'loan-payment',
    title: 'Loan payment',
    description: 'One payment split into the loan itself and its interest.',
    category: OWNERS,
    payload: {
      type: 'general',
      description: 'Loan payment for {{@month}}',
      lines: [
        debit('Part of the loan paid back', 'long_term_liability'),
        debit('Interest for the month'),
        credit('Paid from the bank account', 'cash'),
      ],
    },
  },
  {
    id: 'loan-interest',
    title: 'Loan interest owed',
    description: 'Interest of this month that is paid later.',
    category: OWNERS,
    payload: {
      type: 'adjustment',
      description: 'Loan interest for {{@month}}',
      lines: [
        debit('Interest of the period'),
        credit('Interest owed to the lender', 'current_liability'),
      ],
    },
  },
  {
    id: 'owner-contribution',
    title: 'Money put in by an owner',
    description: 'An owner’s own money paid into the business.',
    category: OWNERS,
    payload: {
      type: 'general',
      description: 'Owner contribution',
      lines: [
        debit('Paid into the bank account', 'cash'),
        credit('Owner’s contribution', 'equity'),
      ],
    },
  },
  {
    id: 'owner-withdrawal',
    title: 'Money taken out by an owner',
    description: 'A withdrawal that is not pay.',
    category: OWNERS,
    payload: {
      type: 'general',
      description: 'Owner withdrawal',
      lines: [
        debit('Taken out by the owner', 'equity'),
        credit('Paid from the bank account', 'cash'),
      ],
    },
  },
  {
    id: 'dividend',
    title: 'Dividend declared',
    description: 'Profit set aside for shareholders until it is paid.',
    category: OWNERS,
    payload: {
      type: 'general',
      description: 'Dividend declared',
      lines: [
        debit('Dividend from past profits', 'retained_earnings'),
        credit('Dividend to pay', 'current_liability'),
      ],
    },
  },
  {
    id: 'move-cost',
    title: 'Move a cost to another account',
    description: 'Something booked on the wrong account.',
    category: CORRECTIONS,
    payload: {
      type: 'adjustment',
      description: 'Correction: cost booked on the wrong account',
      lines: [debit('Where it belongs'), credit('Where it was booked')],
    },
  },
  {
    id: 'share-cost',
    title: 'Share a cost between branches',
    description: 'One bill split over cost centers, such as rent or internet.',
    category: CORRECTIONS,
    payload: {
      type: 'adjustment',
      description: 'Shared cost for {{@month}}',
      lines: [
        debit('First branch’s share'),
        debit('Second branch’s share'),
        debit('Third branch’s share'),
        credit('Shared out from'),
      ],
    },
  },
  {
    id: 'personal-expense',
    title: 'Personal cost paid by the business',
    description: 'A private purchase on the business card, owed back by the owner.',
    category: CORRECTIONS,
    payload: {
      type: 'adjustment',
      description: 'Correction: personal cost paid by the business',
      lines: [debit('Owed back by the owner'), credit('Taken out of business costs')],
    },
  },
];

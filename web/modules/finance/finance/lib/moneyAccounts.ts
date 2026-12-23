/**
 * Which chart accounts hold the company's own money, per use. The server
 * keeps the same sets (`service/money_accounts.go`) and refuses the rest.
 */
import type { ErpRecord } from '@erp/kit/entity';

export type MoneyAccountUse = 'receipt' | 'disbursement' | 'transfer' | 'reconcile';

const HELD: Readonly<Record<string, string>> = {
  cash: 'asset',
  bank: 'asset',
  card_clearing: 'asset',
  cash_in_transit: 'asset',
};

const ACCOUNTS: Readonly<Record<MoneyAccountUse, Readonly<Record<string, string>>>> = {
  receipt: HELD,
  disbursement: { ...HELD, credit_card: 'liability' },
  transfer: { ...HELD, credit_card: 'liability' },
  reconcile: { cash: 'asset', bank: 'asset', credit_card: 'liability' },
};

const lower = (value: unknown) => (typeof value === 'string' ? value.trim().toLowerCase() : '');

/** The active accounts of `accounts` that `use` may name. */
export function moneyAccounts(
  accounts: readonly ErpRecord[] | undefined,
  use: MoneyAccountUse,
): readonly ErpRecord[] {
  const allowed = ACCOUNTS[use];
  return (accounts ?? []).filter((account) => {
    const type = allowed[lower(account['account_subtype'])];
    return (
      account['is_active'] !== false &&
      type !== undefined &&
      lower(account['account_type']) === type
    );
  });
}

/** "1010 Bank account" */
export function accountLabel(account: ErpRecord | undefined): string {
  return [account?.['account_code'], account?.['account_name']]
    .filter((part): part is string => typeof part === 'string' && part.trim() !== '')
    .join(' ');
}

/** An account's own currency, or the company's when it has none. */
export function accountCurrency(account: ErpRecord | undefined, base: string): string {
  const code = typeof account?.['currency'] === 'string' ? account['currency'].trim() : '';
  return (code || base).toUpperCase();
}

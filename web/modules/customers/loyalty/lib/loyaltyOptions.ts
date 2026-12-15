import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { isTakeBack } from './loyaltyHub';

/** Labels and tones the loyalty manifest and the hub share. */

export const LEDGER_TYPES: readonly ErpFieldOption[] = [
  { value: 'EARN', label: 'Earned', tone: 'good' },
  { value: 'REDEEM', label: 'Redeemed', tone: 'accent' },
  { value: 'VOID', label: 'Voided', tone: 'bad' },
  { value: 'RETURN', label: 'Returned', tone: 'warn' },
  { value: 'RETURN_RESTORE', label: 'Restored', tone: 'neutral' },
];

export const PROGRAM_STATUSES: readonly ErpFieldOption[] = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' },
  { value: 'draft', label: 'Draft', tone: 'warn' },
];

/** A ledger entry's kind (stored upper-case); an unknown kind keeps its raw name. */
export function ledgerType(value: unknown): ErpFieldOption {
  const raw = String(value ?? '');
  const type = raw.toUpperCase();
  return (
    LEDGER_TYPES.find((option) => option.value === type) ?? {
      value: type,
      label: raw || 'Entry',
      tone: 'neutral',
    }
  );
}

const TAKEN_BACK: ErpFieldOption = { value: 'TAKE_BACK', label: 'Taken back', tone: 'warn' };

/** A ledger row's kind, telling points taken back by hand apart from a voided sale. */
export function ledgerEntryType(row: ErpRecord): ErpFieldOption {
  return isTakeBack(row) ? TAKEN_BACK : ledgerType(row['transaction_type']);
}

/** A program's status (stored lower-case); an unknown one is capitalised and neutral. */
export function programStatus(value: unknown): ErpFieldOption {
  const status = String(value ?? '').toLowerCase();
  return (
    PROGRAM_STATUSES.find((option) => option.value === status) ?? {
      value: status,
      label: status ? status.charAt(0).toUpperCase() + status.slice(1) : '—',
      tone: 'neutral',
    }
  );
}

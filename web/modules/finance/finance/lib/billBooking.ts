import type { ErpRecord } from '@erp/kit/entity';
import { ASSET_CATEGORIES } from '@erp/kit/assetCategories';
import { EXPENSE_CATEGORIES } from '../paymentOptions';

/**
 * Where a supplier bill line is booked, as one form value: `''` a general
 * expense, `category:rent` an expense category, `account:<id>` an account,
 * `asset:computers` a new fixed asset of that type, `draft:<id>` a draft asset
 * on the register, `landed` freight or duty already added to stock costs.
 */
export type Booking = string;

export const GENERAL_EXPENSE: Booking = '';
export const LANDED_COST: Booking = 'landed';

export interface BookingGroup {
  readonly label: string;
  readonly options: readonly { readonly value: Booking; readonly label: string }[];
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

/**
 * An account a line may be booked to. The server also refuses the accounts
 * automatic postings keep (payables, inventory, bank): the standard ones are
 * system accounts, so they are left out here.
 */
function bookable(account: ErpRecord): boolean {
  if (account['is_active'] === false) return false;
  const type = text(account['account_type']).toLowerCase();
  if (type === 'expense') return true;
  return (
    (type === 'asset' || type === 'liability') &&
    account['is_system_account'] !== true &&
    text(account['account_subtype']) !== 'cash'
  );
}

/** The choices for a line, after "General expenses". */
export function bookingGroups(
  accounts: readonly ErpRecord[],
  draftAssets: readonly ErpRecord[],
): readonly BookingGroup[] {
  return [
    {
      label: 'Expense categories',
      options: EXPENSE_CATEGORIES.map((c) => ({ value: `category:${c.value}`, label: c.label })),
    },
    {
      label: 'Fixed asset to register',
      options: ASSET_CATEGORIES.map((c) => ({ value: `asset:${c.value}`, label: c.label })),
    },
    {
      label: 'Fixed asset already drafted',
      options: draftAssets.map((asset) => ({
        value: `draft:${String(asset.id)}`,
        label: [text(asset['asset_code']), text(asset['name'])].filter(Boolean).join(' '),
      })),
    },
    {
      label: 'Stock',
      options: [{ value: LANDED_COST, label: 'Landed cost (freight, duty…)' }],
    },
    {
      label: 'Accounts',
      options: accounts.filter(bookable).map((account) => ({
        value: `account:${String(account.id)}`,
        label: `${text(account['account_code'])} ${text(account['account_name'])}`.trim(),
      })),
    },
  ].filter((group) => group.options.length > 0);
}

/** What the bill line sends for a booking. */
export function bookingFields(booking: Booking): Record<string, unknown> {
  if (booking === LANDED_COST) return { landed_cost: true };
  const at = booking.indexOf(':');
  const value = booking.slice(at + 1);
  switch (booking.slice(0, Math.max(at, 0))) {
    case 'category':
      return { expense_category: value };
    case 'account':
      return { account_id: value };
    case 'asset':
      return { fixed_asset: true, asset_category: value };
    case 'draft':
      return { fixed_asset: true, asset_id: value };
    default:
      return {};
  }
}

/** The booking a saved bill line has; a fixed asset is bought once, so it is not repeated. */
function repeatableBooking(line: Readonly<Record<string, unknown>>): Booking {
  if (line['landed_cost'] === true || line['fixed_asset'] === true) return GENERAL_EXPENSE;
  const category = text(line['expense_category']);
  if (category) return `category:${category}`;
  const account = text(line['account_id']);
  return account ? `account:${account}` : GENERAL_EXPENSE;
}

const plain = (value: string) => value.toLowerCase().replace(/\s+/g, ' ').trim();

/** How the supplier's last bill was booked, line by line. */
export type LastBooking = readonly { readonly description: string; readonly booking: Booking }[];

/** Reads the most recent bill that was not cancelled. */
export function lastBooking(bills: readonly ErpRecord[]): LastBooking {
  const bill = bills.find((b) => b['status'] !== 'cancelled' && b['status'] !== 'voided');
  const items = Array.isArray(bill?.['items']) ? (bill['items'] as unknown[]) : [];
  return items.flatMap((item) =>
    item && typeof item === 'object'
      ? [
          {
            description: plain(text((item as Record<string, unknown>)['description'])),
            booking: repeatableBooking(item as Record<string, unknown>),
          },
        ]
      : [],
  );
}

/** The last bill's lines whose booking can still be chosen: an account may have been closed since. */
export function usableBookings(last: LastBooking, groups: readonly BookingGroup[]): LastBooking {
  const values = new Set(groups.flatMap((group) => group.options.map((option) => option.value)));
  return last.filter((line) => line.booking === GENERAL_EXPENSE || values.has(line.booking));
}

/** The booking to offer for a line: its namesake's on the last bill, else that bill's first one. */
export function suggestedBooking(last: LastBooking, description: string): Booking {
  const name = plain(description);
  const same = name ? last.find((line) => line.description === name) : undefined;
  return (same ?? last.find((line) => line.booking))?.booking ?? GENERAL_EXPENSE;
}

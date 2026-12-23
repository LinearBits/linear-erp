import { describe, expect, it } from 'vitest';
import {
  bookingFields,
  bookingGroups,
  lastBooking,
  suggestedBooking,
  usableBookings,
} from './billBooking';

const accounts = [
  { id: 'rent', account_code: '6100', account_name: 'Rent', account_type: 'expense' },
  { id: 'old', account_code: '6101', account_type: 'expense', is_active: false },
  { id: 'prepaid', account_code: '1300', account_name: 'Prepaid', account_type: 'asset' },
  { id: 'ap', account_code: '2000', account_type: 'liability', is_system_account: true },
  { id: 'petty', account_code: '1020', account_type: 'asset', account_subtype: 'cash' },
  { id: 'sales', account_code: '4000', account_type: 'revenue' },
];

describe('bill line booking', () => {
  it('offers the accounts a bill may be booked to, and only draft assets there are', () => {
    const groups = bookingGroups(accounts, []);
    expect(groups.map((g) => g.label)).not.toContain('Fixed asset already drafted');
    expect(groups.find((g) => g.label === 'Accounts')?.options).toEqual([
      { value: 'account:rent', label: '6100 Rent' },
      { value: 'account:prepaid', label: '1300 Prepaid' },
    ]);
    expect(bookingGroups([], [{ id: 'fa1', asset_code: 'FA-1', name: 'Van' }])).toContainEqual({
      label: 'Fixed asset already drafted',
      options: [{ value: 'draft:fa1', label: 'FA-1 Van' }],
    });
  });

  it('sends the fields of each booking', () => {
    expect(bookingFields('')).toEqual({});
    expect(bookingFields('landed')).toEqual({ landed_cost: true });
    expect(bookingFields('category:rent')).toEqual({ expense_category: 'rent' });
    expect(bookingFields('account:a:1')).toEqual({ account_id: 'a:1' });
    expect(bookingFields('draft:fa1')).toEqual({ fixed_asset: true, asset_id: 'fa1' });
  });

  it('repeats how the last live bill was booked, line by line, and never an asset', () => {
    const last = lastBooking([
      { id: 'b2', status: 'cancelled', items: [{ description: 'x', account_id: 'wrong' }] },
      {
        id: 'b1',
        status: 'paid',
        items: [
          { description: 'Router', fixed_asset: true, asset_category: 'computers' },
          { description: 'Line  rental', account_id: 'rent' },
          { description: 'Calls', expense_category: 'utilities', account_id: 'util' },
        ],
      },
    ]);
    expect(suggestedBooking(last, 'calls')).toBe('category:utilities');
    expect(suggestedBooking(last, 'Something new')).toBe('account:rent');
    expect(suggestedBooking(last, 'Router')).toBe('');
    expect(suggestedBooking([], 'Router')).toBe('');
    // An account closed since is not offered again.
    expect(suggestedBooking(usableBookings(last, bookingGroups([], [])), 'new')).toBe(
      'category:utilities',
    );
  });
});

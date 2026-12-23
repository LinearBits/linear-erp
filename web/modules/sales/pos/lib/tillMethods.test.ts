import { describe, expect, it } from 'vitest';
import { tillAccount } from './tillMethods';

describe('tillAccount', () => {
  it('follows the server: credit must be allowed and have a limit', () => {
    expect(tillAccount(null, 2)).toBeNull();
    expect(tillAccount({ allow_credit: true, credit_limit: 0 }, 2)).toBeNull();
    expect(tillAccount({ allow_credit: false, credit_limit: 100 }, 2)).toBeNull();
    expect(
      tillAccount({ allow_credit: true, credit_limit: '100', account_balance: '85.5' }, 2),
    ).toEqual({ owes: 85.5, limit: 100, left: 14.5 });
    expect(
      tillAccount({ allow_credit: true, credit_limit: 100, account_balance: 120 }, 2)?.left,
    ).toBe(0);
  });
});

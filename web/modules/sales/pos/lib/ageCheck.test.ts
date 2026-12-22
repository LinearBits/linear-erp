import { describe, expect, it } from 'vitest';
import { latestBirthDate, orderMinAge, requiredAge, withMinAge } from './ageCheck';

describe('age check', () => {
  it('reads the product as the server does', () => {
    expect(requiredAge({ requires_age_verification: false, min_age: 21 })).toBeUndefined();
    expect(requiredAge({ requires_age_verification: true, min_age: null })).toBe(18);
    expect(requiredAge({ requires_age_verification: true, min_age: 21 })).toBe(21);
  });

  it('dates the youngest buyer by the calendar, leap days included', () => {
    expect(latestBirthDate(18, '2026-12-22')).toBe('2008-12-22');
    expect(latestBirthDate(18, '2028-02-29')).toBe('2010-02-28');
    expect(latestBirthDate(18, '2026-03-01')).toBe('2008-03-01');
  });

  it('needs the highest age on the order, as the server names it', () => {
    const line = (productId: string, minAge?: number) => ({
      key: productId,
      productId,
      name: productId,
      quantity: 1,
      tax: null,
      minAge,
    });
    expect(orderMinAge([line('bread')])).toBe(0);
    expect(orderMinAge([line('beer', 18), line('spirits', 21)])).toBe(21);
    expect(orderMinAge(withMinAge([line('bread'), line('knife')], ['knife'], 18))).toBe(18);
  });
});

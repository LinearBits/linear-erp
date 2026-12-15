import { expect, it } from 'vitest';
import { filterCompanies } from './companies';

const cafe = { id: 'cafe', name: 'Café Lima', city: 'São Paulo', code: 'SP-85' };
const closed = { id: 'closed', name: 'Cafe', city: 'Paris', is_active: false };

it('matches all terms across company fields and keeps the status filter active', () => {
  const rows = [cafe, closed];
  expect(filterCompanies(rows, 'sp-85  SAO cafe', 'all')).toEqual([cafe]);
  expect(filterCompanies(rows, 'cafe paris', 'active')).toEqual([]);
  expect(filterCompanies(rows, 'CAFÉ', 'inactive')).toEqual([closed]);
  expect(filterCompanies(rows, '  ', 'active')).toEqual([cafe]);
  expect(filterCompanies(rows, 'closed', 'all')).toEqual([]);
});

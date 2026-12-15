import type { PayrollBracket } from './types.js';

// The Egyptian companies' payroll income-tax table, in EGP of annual taxable
// income.
export const payrollBrackets: PayrollBracket[] = [
  { name: 'Up to 40,000', from: 0, upTo: 40000, rate: 0 },
  { name: '40,000 - 55,000', from: 40000, upTo: 55000, rate: 10 },
  { name: '55,000 - 70,000', from: 55000, upTo: 70000, rate: 15 },
  { name: '70,000 - 200,000', from: 70000, upTo: 200000, rate: 20 },
  { name: '200,000 - 400,000', from: 200000, upTo: 400000, rate: 22.5 },
  { name: '400,000 - 1,200,000', from: 400000, upTo: 1200000, rate: 25 },
  { name: 'Above 1,200,000', from: 1200000, upTo: null, rate: 27.5 },
];

import { describe, expect, it } from 'vitest';
import { payslipDocument } from './printPayslip';

describe('payslipDocument', () => {
  it('escapes every value and groups the sections', () => {
    const html = payslipDocument({
      company: 'Café <b>',
      employee: 'A & B',
      period: 'Nov 1 – Nov 30',
      status: 'Paid',
      money: (v) => `EGP ${v}`,
      rows: [
        { key: 'e', label: '<script>x</script>', amount: 100, total: false, section: 'earnings' },
        { key: 'gross', label: 'Gross pay', amount: 100, total: true, section: 'earnings' },
        { key: 'net', label: 'Net pay', amount: 90, total: true, section: 'deductions' },
      ],
    });
    expect(html).not.toContain('<script>');
    expect(html).toContain('&lt;script&gt;');
    expect(html).toContain('Café &lt;b&gt;');
    expect(html).toContain('A &amp; B');
    expect(html).toContain('<h2>Earnings</h2>');
    expect(html).not.toContain('Paid by the employer');
  });
});

import { describe, expect, it } from 'vitest';
import { buildPayslipHtml, escapeHtml } from './payslipPrint';

describe('buildPayslipHtml', () => {
  const html = buildPayslipHtml({
    company: 'Acme <Ltd>',
    employee: 'Amy "A" O’Neil',
    period: 'Nov 1 – Nov 30',
    payDate: 'Nov 30',
    status: 'Paid',
    runNumber: 'PR-7',
    money: (n) => `EGP ${n.toFixed(2)}`,
    issued: 'Printed Nov 28, 2026',
    rows: [
      { key: 'b', section: 'earnings', label: 'Base pay', amount: 1000, total: false },
      { key: 'gross', section: 'earnings', label: 'Gross pay', amount: 1000, total: true },
      { key: 't', section: 'deductions', label: '<script>x</script>', amount: -100, total: false },
      { key: 'net', section: 'deductions', label: 'Net pay', amount: 900, total: true },
      { key: 'e', section: 'employer', label: 'Social insurance', amount: 90, total: false },
    ],
  });

  it('escapes every value', () => {
    expect(html).toContain('Acme &lt;Ltd&gt;');
    expect(html).toContain('Amy &quot;A&quot; O’Neil');
    expect(html).not.toContain('<script>x');
  });

  it('heads each section once and marks the totals', () => {
    expect(html.match(/class="section"/g)).toHaveLength(3);
    expect(html.match(/class="total"/g)).toHaveLength(2);
    expect(html).toContain('Paid by the employer');
    expect(html).toContain('EGP -100.00');
    expect(html).toContain('PR-7');
  });

  it('escapes quotes and ampersands', () => {
    expect(escapeHtml(`a&'b`)).toBe('a&amp;&#39;b');
  });
});

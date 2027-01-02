// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { printHtml } from '@erp/components/printFrame';
import { MyPayslipsPanel } from './MyPayslipsPanel';

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: {
      yearToDate: { gross: 5000, tax: 500, net: 4500 },
      payslips: [
        {
          id: 'ps-1',
          start: '2026-11-01',
          end: '2026-11-30',
          status: 'paid',
          currency: 'USD',
          totals: { gross: 5000, deductions: 500, net: 4500, employer: 600 },
          lines: [
            { key: 'base', label: 'Base salary', amount: 5000, section: 'earnings' },
            { key: 'tax', label: 'Income tax', amount: 500, section: 'deductions' },
          ],
        },
      ],
    },
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'c1', name: 'Acme Corp' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/printFrame', () => ({ printHtml: vi.fn(() => true) }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('MyPayslipsPanel', () => {
  it('opens a payslip with a right-hand print preview matching printHtml', () => {
    render(<MyPayslipsPanel name="Nadia Hassan" />);
    fireEvent.click(screen.getByRole('button', { name: /Nov/ }));

    const preview = screen.getByRole('region', { name: 'Print preview' });
    const iframe = preview.querySelector('iframe');
    expect(iframe?.getAttribute('srcdoc')).toContain('Acme Corp');
    expect(iframe?.getAttribute('srcdoc')).toContain('Nadia Hassan');

    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(printHtml).toHaveBeenCalledWith(iframe?.getAttribute('srcdoc'));
  });
});

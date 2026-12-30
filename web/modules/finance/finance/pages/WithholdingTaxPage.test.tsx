// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  answers: {} as Record<string, unknown>,
  call: vi.fn(async () => ({})),
  can: (_permission: string) => true,
  toast: vi.fn(),
  print: vi.fn(() => true),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key ? mocks.answers[key.split(':').slice(0, 3).join(':')] : undefined,
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call, getEntity: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => mocks.can(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ id: 'co', name: 'Corner Shop' }),
  useErpSession: () => ({ status: 'ready', selection: { companyId: 'co' } }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@erp/components/printFrame', () => ({ printElement: mocks.print }));
vi.mock('@linearbits/sdk/ui', async (load) => ({
  ...(await load<object>()),
  useToast: () => ({ push: mocks.toast }),
}));

import WithholdingTaxPage from './WithholdingTaxPage';

const row = {
  payment_id: 'p1',
  payment_number: 'PAY-7',
  date: '2026-12-02',
  party_id: 'x',
  party_name: 'Nile Services',
  party_tax_id: '123-456',
  document_number: 'B-9',
  type_code: 'S',
  type_name: 'Services',
  rate: 3,
  base: 1000,
  withheld: 30,
  certificate_number: 'WHT-000004',
  certificate_date: '2026-12-02',
  voided: false,
  reversal: false,
};

function renderSide(side: 'supplier' | 'customer', rows: readonly object[], missing = 0) {
  mocks.answers[`fn:getWithholdingReport:${side}`] = {
    side,
    rows,
    base: 1000,
    withheld: 30,
    missing_certificates: missing,
  };
  render(
    <MemoryRouter initialEntries={[`/erp/finance/withholding-tax?side=${side}`]}>
      <WithholdingTaxPage />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.can = () => true;
  vi.clearAllMocks();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
});

describe('WithholdingTaxPage', () => {
  it('searches certificates and filters reversals without changing the period totals', () => {
    renderSide(
      'customer',
      [
        row,
        { ...row, payment_id: 'p2', payment_number: 'PAY-8', withheld: 5, certificate_number: '' },
        {
          ...row,
          payment_id: 'p3',
          payment_number: 'PAY-9',
          withheld: -5,
          voided: true,
          reversal: true,
        },
      ],
      1,
    );
    fireEvent.change(screen.getByLabelText('Certificate status'), { target: { value: 'missing' } });
    expect(screen.getByText('PAY-8')).toBeTruthy();
    expect(screen.queryByText('PAY-9')).toBeNull();
    expect(screen.getByText(/1 payment · .*5.00 deducted/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Certificate status'), { target: { value: 'voided' } });
    expect(screen.getByText('Taken back')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find payments' }), {
      target: { value: 'wht-000004' },
    });
    expect(screen.getByText('PAY-7')).toBeTruthy();
    expect(screen.queryByText('PAY-8')).toBeNull();
  });

  it('prints a supplier’s certificate, and none for a voided payment', () => {
    mocks.answers['entity:Company:withholding-certificate'] = {
      name: 'Corner Shop',
      legal_name: 'Corner Shop LLC',
      tax_id: '999',
    };
    renderSide('supplier', [
      row,
      { ...row, base: -5, withheld: -1, payment_id: 'p2', voided: true, reversal: true },
    ]);
    expect(screen.getByText('Taken back')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'WHT-000004' }));
    expect(screen.getByText('Corner Shop LLC')).toBeTruthy();
    expect(screen.getAllByText(/Tax number 123-456/).length).toBeGreaterThan(1);
    fireEvent.click(screen.getByRole('button', { name: 'Print' }));
    expect(mocks.print).toHaveBeenCalledWith(expect.any(HTMLElement), 'Certificate WHT-000004');
  });

  it('records the certificate a customer sent', async () => {
    renderSide('customer', [{ ...row, certificate_number: '', certificate_date: '' }], 1);
    fireEvent.click(screen.getByRole('button', { name: 'Record' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByText('Enter the number on the certificate.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Certificate number/), { target: { value: ' C-1 ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('recordWithholdingCertificate', {
        payment_id: 'p1',
        certificate_number: 'C-1',
      }),
    );
    expect(mocks.toast).toHaveBeenCalledWith('Certificate recorded', 'success');
  });

  it('only shows what is missing to someone who cannot change payments', () => {
    mocks.can = (permission) => permission !== 'payment:edit';
    renderSide('customer', [{ ...row, certificate_number: '' }], 1);
    expect(screen.getByText('Not received')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Record' })).toBeNull();
  });
});

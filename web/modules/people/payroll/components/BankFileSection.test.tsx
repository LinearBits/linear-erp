// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import type { BankFile } from '../lib/payslip';
import { BankFileSection } from './BankFileSection';

const money = (value: number) => `$${value.toFixed(2)}`;
const FILE: BankFile = {
  runNumber: 'PR-0001',
  payDate: '2026-11-30',
  currency: 'USD',
  transfers: [
    {
      employeeId: 'e-1',
      name: 'Ana Ruiz',
      bank: 'First Bank',
      account: '1234',
      amount: 980,
      reference: 'PR-0001',
    },
  ],
  withoutAccount: [
    { employeeId: 'e-2', name: 'Bo Chen', bank: '', account: '', amount: 670, reference: '' },
  ],
  total: 980,
};

function bank(data: BankFile | undefined): ErpResource<BankFile> {
  return { data, error: null, errorStatus: null, loading: data === undefined, reload: vi.fn() };
}

function section(prepared: boolean, data: BankFile | undefined, onPrepare = vi.fn()) {
  return (
    <MemoryRouter>
      <BankFileSection
        runName="PR-0001"
        prepared={prepared}
        onPrepare={onPrepare}
        bank={bank(data)}
        money={money}
      />
    </MemoryRouter>
  );
}

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('BankFileSection', () => {
  it('lands focus on the bank file once it is prepared', () => {
    const onPrepare = vi.fn();
    const view = render(section(false, undefined, onPrepare));
    const prepare = screen.getByRole('button', { name: 'Prepare bank file' });
    prepare.focus();
    fireEvent.click(prepare);
    expect(onPrepare).toHaveBeenCalledTimes(1);
    view.rerender(section(true, undefined));
    view.rerender(section(true, FILE));
    expect(document.activeElement).toBe(screen.getByRole('group', { name: 'Bank file' }));
  });

  it('withdraws the bank export if the latest read fails', () => {
    render(
      <MemoryRouter>
        <BankFileSection
          runName="PR-0001"
          prepared
          onPrepare={vi.fn()}
          bank={{ ...bank(FILE), lastError: 'Offline' }}
          money={money}
        />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('button', { name: /Download Bank file/ })).toBeNull();
    expect(screen.getByText('Could not load the bank file.')).toBeTruthy();
  });

  it('names who has no account and totals the transfers', () => {
    render(section(true, FILE));
    expect(screen.getByRole('alert').textContent).toBe(
      '1 employee without a bank account, paid another way: Bo Chen ($670.00).',
    );
    const table = screen.getByRole('table', { name: 'Bank transfers' });
    expect(table.querySelector('tfoot')?.textContent).toBe('Total of 1 transfer$980.00');
  });
});

/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { useTaxCalculatorInputs } from '../hooks/useTaxCalculatorInputs';
import { readRules, readZones, taxCoverage } from '../lib/taxCoverage';
import { TaxCalculator } from './TaxCalculator';

afterEach(cleanup);

const rules = readRules([{ id: 'vat', name: 'VAT', rate: 14, tax_zone_id: 'eg' }]);
const coverage = taxCoverage(readZones([{ id: 'eg', name: 'Egypt', is_default: true }]), rules);

function Harness() {
  const inputs = useTaxCalculatorInputs();
  const [open, setOpen] = useState(true);
  return (
    <MemoryRouter>
      <button tabIndex={0} type="button" onClick={() => setOpen(!open)}>
        Toggle
      </button>
      {open && (
        <TaxCalculator
          inputs={inputs}
          zones={coverage.zones}
          rules={rules}
          categories={[]}
          defaultZoneId="eg"
          money={(value) => value.toFixed(2)}
        />
      )}
    </MemoryRouter>
  );
}

describe('TaxCalculator', () => {
  it('keeps what was typed when the calculator is hidden and shown again', () => {
    render(<Harness />);
    fireEvent.change(screen.getByLabelText('Net amount'), { target: { value: '250' } });
    expect(screen.getByText('285.00')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Toggle' }));
    fireEvent.click(screen.getByRole('button', { name: 'Toggle' }));

    expect((screen.getByLabelText('Net amount') as HTMLInputElement).value).toBe('250');
  });

  it('flags a bad amount once the field is left, not while it is typed', () => {
    render(<Harness />);
    const amount = screen.getByLabelText('Net amount');

    fireEvent.change(amount, { target: { value: '-' } });
    expect(screen.queryByRole('alert')).toBeNull();
    expect(amount.getAttribute('aria-invalid')).not.toBe('true');
    expect(screen.queryByText(/^Tax at/)).toBeNull();

    fireEvent.blur(amount);
    expect(screen.getByRole('alert').textContent).toBe('Enter an amount of zero or more.');
    expect(amount.getAttribute('aria-invalid')).toBe('true');

    fireEvent.change(amount, { target: { value: '-5' } });
    expect(screen.getByRole('alert')).toBeTruthy();

    fireEvent.change(amount, { target: { value: '5' } });
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByText('5.70')).toBeTruthy();

    fireEvent.change(amount, { target: { value: '.' } });
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('quotes the default zone when the zone picked earlier is gone', () => {
    render(
      <MemoryRouter>
        <TaxCalculator
          inputs={{
            zoneId: 'deleted',
            setZoneId: () => undefined,
            category: '',
            setCategory: () => undefined,
            amount: '100',
            setAmount: () => undefined,
          }}
          zones={coverage.zones}
          rules={rules}
          categories={[]}
          defaultZoneId="eg"
          money={(value) => value.toFixed(2)}
        />
      </MemoryRouter>,
    );
    expect((screen.getByLabelText('Zone') as HTMLSelectElement).value).toBe('eg');
    expect(screen.getByText('114.00')).toBeTruthy();
  });

  it('quotes in the currency’s decimals: whole units where it has none', () => {
    render(
      <MemoryRouter>
        <TaxCalculator
          inputs={{
            zoneId: 'eg',
            setZoneId: () => undefined,
            category: '',
            setCategory: () => undefined,
            amount: '1005',
            setAmount: () => undefined,
          }}
          zones={coverage.zones}
          rules={rules}
          categories={[]}
          defaultZoneId="eg"
          decimals={0}
          money={(value) => `¥${value}`}
        />
      </MemoryRouter>,
    );
    expect(screen.getAllByText('¥141').length).toBeGreaterThan(0);
    expect(screen.getByText('¥1146')).toBeTruthy();
    expect(screen.queryByText('¥140.7')).toBeNull();
  });

  it('shows loading rows, not the add-a-zone hint, while the setup is read', () => {
    render(
      <MemoryRouter>
        <TaxCalculator
          inputs={{
            zoneId: '',
            setZoneId: () => undefined,
            category: '',
            setCategory: () => undefined,
            amount: '100',
            setAmount: () => undefined,
          }}
          zones={[]}
          rules={[]}
          categories={[]}
          defaultZoneId=""
          loading
          money={(value) => value.toFixed(2)}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'Loading the tax setup' })).toBeTruthy();
    expect(screen.queryByText('Add a zone to quote tax.')).toBeNull();
  });

  it('puts an amount below zero on its field instead of quoting', () => {
    render(
      <MemoryRouter>
        <TaxCalculator
          inputs={{
            zoneId: 'eg',
            setZoneId: () => undefined,
            category: '',
            setCategory: () => undefined,
            amount: '-5',
            setAmount: () => undefined,
          }}
          zones={coverage.zones}
          rules={rules}
          categories={[]}
          defaultZoneId="eg"
          money={(value) => value.toFixed(2)}
        />
      </MemoryRouter>,
    );
    const amount = screen.getByLabelText('Net amount');
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByRole('alert').textContent).toBe('Enter an amount of zero or more.');
    expect(screen.queryByText(/^Tax at/)).toBeNull();
  });
});

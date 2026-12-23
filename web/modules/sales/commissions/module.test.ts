// @vitest-environment happy-dom
import { createElement } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { isFieldEditable } from '@erp/kit/entity';
import { FieldInput } from '@erp/components/EntityForm';
import commissions from './module';

afterEach(cleanup);

function surfaceField(surfaceId: string, key: string) {
  const surface = commissions.entities?.find((s) => s.id === surfaceId);
  if (!surface) throw new Error(`the commission ${surfaceId} surface is missing`);
  const field = surface.fields.find((f) => f.key === key);
  if (!field) throw new Error(`the ${surfaceId} surface has no ${key}`);
  return { surface, field };
}

describe('commissions module', () => {
  it('locks who and which sale an entry is for once it leaves pending, as the server refuses the change', () => {
    for (const key of ['employee_id', 'sale_id', 'commission_amount']) {
      const { surface, field } = surfaceField('entries', key);
      expect(isFieldEditable(surface, field, { id: 'e1', status: 'pending' })).toBe(true);
      for (const status of ['approved', 'paid', 'voided']) {
        expect(isFieldEditable(surface, field, { id: 'e1', status })).toBe(false);
      }
    }
  });

  it('says a manual adjustment may be negative, and that it needs a reason', () => {
    expect(surfaceField('entries', 'commission_amount').field.hint).toMatch(/negative amount/);
    expect(surfaceField('entries', 'adjustment_reason').field.required).toBe(true);
  });

  it('keeps what invoices and credit notes wrote out of hand', () => {
    for (const key of ['invoice_id', 'credit_note_id', 'earn_on', 'earned_date']) {
      expect(surfaceField('entries', key).field.readOnly).toBe(true);
    }
    const { field } = surfaceField('rules', 'earn_on');
    expect(field.options?.map((option) => option.value)).toEqual(['issued', 'paid']);
  });

  it('offers a rule the till, invoices or both, and shows an old one as matching no sales', () => {
    const { field } = surfaceField('rules', 'sales_channel');
    const optionsFor = (value: string) => {
      render(createElement(FieldInput, { field, value, onChange: () => {} }));
      const labels = screen.getAllByRole('option').map((option) => option.textContent);
      cleanup();
      return labels;
    };
    expect(optionsFor('')).toEqual(['—', 'Till (POS)', 'Invoices']);
    expect(optionsFor('online')).toEqual([
      '—',
      'Till (POS)',
      'Invoices',
      'Online (matches no sales)',
    ]);
    expect(optionsFor('sales_order')).toEqual([
      '—',
      'Till (POS)',
      'Invoices',
      'Sales order (matches no sales)',
    ]);
  });
});

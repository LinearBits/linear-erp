// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { RecordProperties } from './RecordProperties';

afterEach(cleanup);

const surface: ErpEntitySurface = {
  id: 'payments',
  title: 'Payments',
  noun: 'Payment',
  entity: 'Payment',
  resource: 'payments',
  titleField: 'name',
  fields: [
    { key: 'name', label: 'Reference', type: 'text' },
    { key: 'notes', label: 'Notes', type: 'longtext' },
    { key: 'tax', label: 'Tax', type: 'money' },
    { key: 'posted', label: 'Posted', type: 'boolean' },
    { key: 'private', label: 'Hidden', type: 'text', detail: false },
    {
      key: 'items',
      label: 'Lines',
      type: 'json',
      readOnly: true,
      rows: {
        noun: 'line',
        fields: [
          { key: 'label', type: 'text', label: 'Item' },
          { key: 'amount', type: 'money', label: 'Amount' },
          { key: 'internal', type: 'text', label: 'Internal', column: false },
        ],
      },
    },
  ],
};
const props = {
  surface,
  record: {
    name: 'P-001',
    posted: false,
    tax: 0,
    private: 'Secret',
    currency: 'EUR',
    items: [{ amount: 23 }],
  },
  context: { fallbackCurrency: 'USD', refLabels: new Map<string, string>() },
};

describe('RecordProperties', () => {
  it('keeps hidden row fields out of a keyboard-scrollable RTL line table', () => {
    render(
      <div dir="rtl">
        <RecordProperties
          {...props}
          record={{
            ...props.record,
            items: [{ label: 'خدمة ABC', amount: 0, internal: 'Secret fee' }, { amount: 9850032 }],
          }}
        />
      </div>,
    );
    expect(screen.getByRole('group', { name: 'Lines' }).tabIndex).toBe(0);
    const table = within(screen.getByRole('table', { name: 'Lines' }));
    expect(table.getByRole('rowheader', { name: 'line 2' })).toBeTruthy();
    expect(table.getByText('خدمة ABC').tagName).toBe('BDI');
    expect(table.getByText(formatMoney(0, 'EUR')).closest('td')?.className).toContain(
      'tabular-nums',
    );
    expect(table.queryByText('Secret fee')).toBeNull();
    expect(table.queryByRole('columnheader', { name: 'Internal' })).toBeNull();
  });

  it('keeps zero and false values and never exposes hidden fields when showing empty properties', () => {
    render(<RecordProperties {...props} review />);
    expect(screen.getByText('No')).toBeTruthy();
    expect(screen.getByText(formatMoney(0, 'EUR'))).toBeTruthy();
    expect(screen.queryByText('P-001')).toBeNull();
    expect(screen.queryByText('Notes')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show 1 empty field' }));
    expect(screen.getByText('Notes')).toBeTruthy();
    expect(screen.queryByText('Secret')).toBeNull();
    expect(screen.queryByText('Hidden')).toBeNull();
  });

  it('uses the record currency in line tables and keeps empty fields visible by default in a sheet', () => {
    render(<RecordProperties {...props} />);
    expect(screen.getByRole('table', { name: 'Lines' }).textContent).toContain(
      formatMoney(23, 'EUR'),
    );
    expect(screen.getByText('P-001')).toBeTruthy();
    expect(screen.getByText('Notes')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Hide 1 empty field' }));
    expect(screen.queryByText('Notes')).toBeNull();
  });
});

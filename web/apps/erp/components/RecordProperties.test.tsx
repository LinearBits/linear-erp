// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import { formatMoney } from '@erp/kit/format';
import { RecordProperties } from './RecordProperties';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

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
  it('finds visible line values without searching hidden fields or copying table contents', () => {
    render(
      <RecordProperties
        {...props}
        record={{
          ...props.record,
          items: [{ label: 'Recurring service', amount: 23, internal: 'Secret fee' }],
        }}
      />,
    );
    const search = screen.getByRole('searchbox', { name: 'Find a field or value' });
    fireEvent.change(search, { target: { value: 'recurring SERVICE' } });
    expect(screen.getByRole('table', { name: 'Lines' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Copy values' })).toBeNull();
    fireEvent.change(search, { target: { value: formatMoney(23, 'EUR') } });
    expect(screen.getByRole('table', { name: 'Lines' })).toBeTruthy();
    fireEvent.change(search, { target: { value: 'Secret fee' } });
    expect(screen.getByText('No matching fields.')).toBeTruthy();
    expect(screen.queryByRole('table', { name: 'Lines' })).toBeNull();
  });

  it('searches visible line labels and respects conditional columns, nested rows and line currencies', () => {
    const detail: ErpEntitySurface = {
      ...surface,
      fields: [
        ...surface.fields.filter((field) => field.key !== 'items'),
        {
          key: 'items',
          label: 'Lines',
          type: 'json',
          readOnly: true,
          rows: {
            noun: 'line',
            fields: [
              { key: 'label', label: 'Item', type: 'text' },
              { key: 'amount', label: 'Amount', type: 'money' },
              { key: 'currency', label: 'Currency', type: 'text', column: false },
              { key: 'internal', label: 'Note', type: 'text', when: () => false },
            ],
          },
        },
      ],
    };
    render(
      <RecordProperties
        {...props}
        surface={detail}
        record={{
          ...props.record,
          items: {
            items: [{ label: 'Stock', amount: 23, currency: 'USD', internal: 'Private line' }],
          },
        }}
      />,
    );
    const search = screen.getByRole('searchbox', { name: 'Find a field or value' });
    fireEvent.change(search, { target: { value: formatMoney(23, 'USD') } });
    expect(screen.getByRole('table', { name: 'Lines' })).toBeTruthy();
    fireEvent.change(search, { target: { value: 'Private line' } });
    expect(screen.getByText('No matching fields.')).toBeTruthy();
  });

  it('finds displayed values and empty field labels and restores the list on clear', () => {
    render(<RecordProperties {...props} review />);
    const search = screen.getByRole('searchbox', { name: 'Find a field or value' });
    fireEvent.change(search, { target: { value: ' no ' } });
    expect(screen.getByText('No')).toBeTruthy();
    expect(screen.getByText('Notes')).toBeTruthy();
    expect(screen.queryByText('Tax')).toBeNull();
    fireEvent.change(search, { target: { value: 'Secret' } });
    expect(screen.getByText('No matching fields.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear field search' }));
    expect(document.activeElement).toBe(search);
    expect(screen.getByText('Tax')).toBeTruthy();
    expect(screen.queryByText('Notes')).toBeNull();
  });

  it('remembers the chosen field across records and forgets it on unpin', () => {
    const view = render(<RecordProperties {...props} />);
    fireEvent.click(screen.getByRole('button', { name: 'Pin a field' }));
    expect(screen.queryByRole('button', { name: 'Hidden' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Tax' }));
    view.rerender(<RecordProperties {...props} key="next" record={{ ...props.record, tax: 42 }} />);
    expect(view.container.querySelector('dt')?.textContent).toBe('Tax');
    fireEvent.click(screen.getByRole('button', { name: 'Pinned: Tax' }));
    fireEvent.click(screen.getByRole('button', { name: 'Unpin Tax' }));
    expect(view.container.querySelector('dt')?.textContent).toBe('Reference');
  });

  it('copies visible formatted scalar fields and uses a link label instead of its identifier', async () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    const linked = withFieldLink({ key: 'ref', label: 'Account', type: 'ref' as const }, () => ({
      to: '/erp/accounts/1',
      label: 'West shop',
    }));
    const detail = { ...surface, fields: [...surface.fields, linked] };
    render(
      <MemoryRouter>
        <RecordProperties
          {...props}
          surface={detail}
          record={{ ...props.record, ref: 'private-id', items: [{ internal: 'hidden line' }] }}
        />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Copy values' }));
    await waitFor(() =>
      expect(write).toHaveBeenCalledWith(
        `Reference: P-001\nTax: ${formatMoney(0, 'EUR')}\nPosted: No\nAccount: West shop`,
      ),
    );
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'west' } });
    fireEvent.click(screen.getByRole('button', { name: 'Copied' }));
    await waitFor(() => expect(write).toHaveBeenLastCalledWith('Account: West shop'));
  });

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

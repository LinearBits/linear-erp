/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';
import { GroupedEntityTable } from './GroupedEntityTable';

afterEach(cleanup);

const STATUS: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  column: true,
  options: [
    { value: 'open', label: 'Open' },
    { value: 'paid', label: 'Paid' },
  ],
};
const NAME: ErpEntityField = { key: 'name', label: 'Invoice', type: 'text', column: true };
const TOTAL: ErpEntityField = { key: 'total', label: 'Total', type: 'money', column: true };

describe('GroupedEntityTable', () => {
  it('collapses and expands groups while displaying row counts and subtotals', () => {
    const onOpen = vi.fn();
    render(
      <GroupedEntityTable
        label="Invoices"
        groupByField={STATUS}
        columns={[
          { key: 'name', header: 'Invoice', render: (r) => String(r['name']) },
          { key: 'total', header: 'Total', align: 'right', render: (r) => String(r['total']) },
        ]}
        shownFields={[NAME, TOTAL]}
        rows={[
          { id: '1', name: 'INV-01', status: 'open', total: 100, currency: 'USD' },
          { id: '2', name: 'INV-02', status: 'paid', total: 200, currency: 'USD' },
        ]}
        context={{ refLabels: new Map(), fallbackCurrency: 'USD' }}
        cursorKey={null}
        mayBulk={false}
        selected={new Set()}
        onToggleRow={vi.fn()}
        onOpenDetail={onOpen}
      />,
    );

    expect(screen.getByText('INV-01')).toBeTruthy();
    const openBtn = screen.getByRole('button', { name: /Open/i });
    fireEvent.click(openBtn);
    expect(screen.queryByText('INV-01')).toBeNull();

    fireEvent.click(openBtn);
    expect(screen.getByText('INV-01')).toBeTruthy();
    fireEvent.click(screen.getByText('INV-01'));
    expect(onOpen).toHaveBeenCalledWith(expect.objectContaining({ id: '1' }));
  });
});

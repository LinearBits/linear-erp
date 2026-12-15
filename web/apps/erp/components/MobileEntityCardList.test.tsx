/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { MobileEntityCardList } from './MobileEntityCardList';

afterEach(cleanup);

const SURFACE: ErpEntitySurface = {
  id: 'orders',
  entity: 'SalesOrder',
  title: 'Orders',
  noun: 'Order',
  resource: 'sales_orders',
  fields: [
    { key: 'name', label: 'Order', type: 'text', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [{ value: 'confirmed', label: 'Confirmed', tone: 'good' }],
    },
    { key: 'total', label: 'Total', type: 'money', column: true },
  ],
};

describe('MobileEntityCardList', () => {
  it('renders stacked cards with metadata, open action, and context menu trigger', () => {
    const onOpen = vi.fn();
    const onMenu = vi.fn();
    render(
      <MobileEntityCardList
        surface={SURFACE}
        rows={[{ id: 'o1', name: 'SO-100', status: 'confirmed', total: 420, currency: 'USD' }]}
        shownFields={SURFACE.fields}
        loading={false}
        context={{ refLabels: new Map(), fallbackCurrency: 'USD' }}
        mayBulk={false}
        selected={new Set()}
        recordTitle={(r) => String(r['name'])}
        onToggleRow={vi.fn()}
        onOpenDetail={onOpen}
        onRowContextMenu={onMenu}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /^SO-100/i }));
    expect(onOpen).toHaveBeenCalledWith(expect.objectContaining({ id: 'o1' }));

    fireEvent.click(screen.getByRole('button', { name: 'Actions for SO-100' }));
    expect(onMenu).toHaveBeenCalledTimes(1);
  });
});

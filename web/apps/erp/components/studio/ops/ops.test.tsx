/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuditDiffViewer, computeSimpleLineDiff } from './AuditDiffViewer';
import { ChargeBreakdown } from './ChargeBreakdown';
import { RoleImpersonationPopover } from './RoleImpersonationPopover';
import { buildTraceRows, formatTraceDuration, TraceWaterfall } from './TraceWaterfall';

afterEach(cleanup);

describe('studio/ops components', () => {
  it('TraceWaterfall builds hierarchy, collapses children, and inspects selected span', () => {
    expect(formatTraceDuration(250)).toBe('250ms');
    expect(formatTraceDuration(2500)).toBe('2.50s');

    const spans = [
      {
        id: 'root',
        parentId: null,
        name: 'Approve PO',
        startMs: 0,
        endMs: 1000,
        status: 'ok' as const,
        attributes: { poNumber: 'PO-101' },
      },
      {
        id: 'child',
        parentId: 'root',
        name: 'Budget check',
        startMs: 200,
        endMs: 700,
        status: 'error' as const,
      },
    ];
    expect(buildTraceRows(spans, new Set(['root'])).rows).toHaveLength(1);

    render(<TraceWaterfall spans={spans} />);
    expect(screen.getByText('Budget check')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Collapse Approve PO' }));
    expect(screen.queryByText('Budget check')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^Approve PO\b/ }));
    expect(screen.getByText('PO-101')).toBeTruthy();
  });

  it('AuditDiffViewer renders changed drift fields and line diffs', () => {
    expect(computeSimpleLineDiff('a\nb', 'a\nc')).toEqual([
      { kind: 'unchanged', text: 'a' },
      { kind: 'removed', text: 'b' },
      { kind: 'added', text: 'c' },
    ]);

    const { rerender } = render(
      <AuditDiffViewer
        fields={[
          { path: 'tax.rate', label: 'VAT rate', before: 10, after: 14 },
          { path: 'currency', label: 'Currency', before: 'USD', after: 'USD' },
        ]}
      />,
    );
    expect(screen.getByText('VAT rate')).toBeTruthy();
    expect(screen.queryByText('Currency')).toBeNull();

    rerender(<AuditDiffViewer original="old line" modified="new line" />);
    expect(screen.getByText('old line')).toBeTruthy();
    expect(screen.getByText('new line')).toBeTruthy();
  });

  it('RoleImpersonationPopover switches preview role', () => {
    const onSelect = vi.fn();
    render(
      <RoleImpersonationPopover
        activeRoleId="owner"
        roles={[
          { id: 'owner', label: 'Owner', description: 'Full access' },
          { id: 'cashier', label: 'Cashier', description: 'POS only', assuranceLevel: 'AAL1' },
        ]}
        onSelectRole={onSelect}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /Role.*Owner/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: /Cashier/i }));
    expect(onSelect).toHaveBeenCalledWith('cashier');
  });

  it('ChargeBreakdown displays subtotal, discount, tax, and total', () => {
    const { rerender } = render(
      <ChargeBreakdown
        subtotal={100}
        discount={10}
        tax={{ amount: 12.6, percentage: 14, label: 'VAT' }}
        taxStatus="calculated"
        total={102.6}
        currency="USD"
      />,
    );
    expect(screen.getByText('Subtotal')).toBeTruthy();
    expect(screen.getByText('Discount')).toBeTruthy();
    expect(screen.getByText('VAT (14%)')).toBeTruthy();
    expect(screen.getByText('Total due today')).toBeTruthy();

    rerender(<ChargeBreakdown subtotal={100} total={100} taxStatus="failed" />);
    expect(screen.getByText(/Tax could not be estimated/)).toBeTruthy();
  });
});

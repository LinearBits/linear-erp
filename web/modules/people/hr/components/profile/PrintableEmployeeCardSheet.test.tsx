/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PrintableEmployeeCardSheet } from './PrintableEmployeeCardSheet';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'c1', name: 'LinearBits Cairo', isDefault: true }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('PrintableEmployeeCardSheet', () => {
  it('renders employee badge identity, code, company header, and print action', () => {
    render(
      <PrintableEmployeeCardSheet
        open
        onClose={() => undefined}
        name="Nadia Hassan"
        record={{
          id: 'emp-1',
          job_title: 'Operations Lead',
          badge_id: 'EMP-042',
          employment_status: 'active',
          hire_date: '2025-03-01',
          email: 'nadia@linearbits.com',
        }}
      />,
    );

    expect(screen.getByText('LinearBits Cairo')).toBeTruthy();
    expect(screen.getByText('Nadia Hassan')).toBeTruthy();
    expect(screen.getByText('Operations Lead')).toBeTruthy();
    expect(screen.getAllByText('EMP-042').length).toBeGreaterThanOrEqual(1);
    expect(screen.getByRole('region', { name: 'Print preview' })).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Show work email' }));
    expect(screen.queryByText('nadia@linearbits.com')).toBeNull();

    // The styled page prints: a bare frame would drop the card's look.
    const print = vi.fn();
    vi.stubGlobal('print', print);
    fireEvent.click(screen.getByRole('button', { name: 'Print badge' }));
    expect(print).toHaveBeenCalledOnce();
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ApproverPicker } from './ApproverPicker';

const state = vi.hoisted(() => ({ readsEmployees: false, staff: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => state.readsEmployees }));
vi.mock('@erp/components/RefPicker', () => ({ RefPicker: () => <input aria-label="Search" /> }));
vi.mock('../lib/terminalAuth', () => ({ fetchTerminalCashiers: () => state.staff() }));

const person = (employeeId: string, fullName: string, roleTier: string) => ({
  userId: `u-${employeeId}`,
  employeeId,
  fullName,
  roleTier,
  badgeIds: [],
});

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  state.readsEmployees = false;
});

describe('ApproverPicker', () => {
  it('lets a cashier pick from the staff who can approve on this till', async () => {
    state.staff.mockResolvedValue([
      person('e1', 'Sara', 'cashier'),
      person('e2', 'Mona', 'supervisor'),
      person('e3', 'Omar', 'pos_admin'),
    ]);
    const onChange = vi.fn();
    render(<ApproverPicker value="" onChange={onChange} />);
    fireEvent.click(await screen.findByRole('radio', { name: 'Omar' }));
    expect(onChange).toHaveBeenCalledExactlyOnceWith('e3');
    expect(screen.queryByRole('radio', { name: 'Sara' })).toBeNull();
  });

  it('picks the only one who can', async () => {
    state.staff.mockResolvedValue([person('e2', 'Mona', 'supervisor')]);
    const onChange = vi.fn();
    render(<ApproverPicker value="" onChange={onChange} />);
    await screen.findByRole('radio', { name: 'Mona' });
    expect(onChange).toHaveBeenCalledWith('e2');
  });

  it('says what else works when nobody here can', async () => {
    state.staff.mockRejectedValue(new Error('not paired'));
    render(<ApproverPicker value="" onChange={vi.fn()} />);
    expect(await screen.findByText(/Ask remotely, or use their email/)).toBeTruthy();
  });

  it('searches employees for someone who may read them', () => {
    state.readsEmployees = true;
    render(<ApproverPicker value="" onChange={vi.fn()} />);
    expect(screen.getByLabelText('Search')).toBeTruthy();
  });
});

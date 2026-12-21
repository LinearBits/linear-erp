// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ApproverPicker } from './ApproverPicker';

const staff = vi.hoisted(() => vi.fn());
vi.mock('../lib/tillStaff', () => ({ fetchTillApprovers: () => staff() as unknown }));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
});

describe('ApproverPicker', () => {
  it('lets a cashier pick who approves, each with their role', async () => {
    staff.mockResolvedValue([
      { employeeId: 'e2', name: 'Mona', role: 'Manager' },
      { employeeId: 'e3', name: 'Omar', role: 'Admin' },
    ]);
    const onChange = vi.fn();
    render(<ApproverPicker value="" onChange={onChange} />);
    fireEvent.click(await screen.findByRole('radio', { name: /Omar.*Admin/ }));
    expect(onChange).toHaveBeenCalledExactlyOnceWith('e3');
  });

  it('picks the only one who can', async () => {
    staff.mockResolvedValue([{ employeeId: 'e2', name: 'Mona', role: 'Manager' }]);
    const onChange = vi.fn();
    render(<ApproverPicker value="" onChange={onChange} />);
    await screen.findByRole('radio', { name: /Mona/ });
    expect(onChange).toHaveBeenCalledWith('e2');
  });

  it('says what else works when nobody has a PIN, or the list does not load', async () => {
    staff.mockResolvedValueOnce([]);
    render(<ApproverPicker value="" onChange={vi.fn()} />);
    expect(await screen.findByText(/has a till PIN yet. Ask remotely instead/)).toBeTruthy();
    cleanup();
    resetErpResourcesForTests();
    staff.mockRejectedValueOnce(new Error('offline'));
    render(<ApproverPicker value="" onChange={vi.fn()} />);
    expect(
      await screen.findByText('Could not load the managers. Ask remotely instead.'),
    ).toBeTruthy();
  });
});

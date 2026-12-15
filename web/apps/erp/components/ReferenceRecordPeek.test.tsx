/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReferenceRecordPeek } from './ReferenceRecordPeek';

afterEach(cleanup);

describe('ReferenceRecordPeek', () => {
  it('loads and displays referenced record summary on click and closes on Escape', async () => {
    const loadRecord = vi.fn().mockResolvedValue({
      id: 'cust_1',
      name: 'Acme Logistics',
      status: 'vip',
      city: 'Cairo',
    });

    render(
      <MemoryRouter>
        <ReferenceRecordPeek
          entity="Customer"
          recordId="cust_1"
          label="Customer"
          href="/erp/customers/profile?id=cust_1"
          loadRecord={loadRecord}
        >
          Acme Logistics
        </ReferenceRecordPeek>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Preview Customer' }));
    await waitFor(() => expect(loadRecord).toHaveBeenCalledWith('Customer', 'cust_1'));
    expect(await screen.findByText('Cairo')).toBeTruthy();
    expect(screen.getByRole('link', { name: /Open full record/i })).toBeTruthy();

    const parentEscape = vi.fn();
    window.addEventListener('keydown', parentEscape);
    try {
      fireEvent.keyDown(window, { key: 'Escape' });
      expect(screen.queryByRole('dialog', { name: 'Customer preview' })).toBeNull();
      expect(parentEscape).not.toHaveBeenCalled();
    } finally {
      window.removeEventListener('keydown', parentEscape);
    }
  });
});

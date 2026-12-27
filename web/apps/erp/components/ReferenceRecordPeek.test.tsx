/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { ReferenceRecordPeek } from './ReferenceRecordPeek';

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  resetErpSessionForTests();
});

function renderPeek(loadRecord: (entity: string, id: string) => Promise<Record<string, unknown>>) {
  return render(
    <MemoryRouter>
      <ReferenceRecordPeek
        entity="Customer"
        recordId="cust_1"
        label="Customer"
        loadRecord={loadRecord}
      >
        Customer
      </ReferenceRecordPeek>
    </MemoryRouter>,
  );
}

const toggle = () => fireEvent.click(screen.getByRole('button', { name: 'Preview Customer' }));

describe('ReferenceRecordPeek', () => {
  it('keeps the preview open and focus inside it while retrying a failed lookup', async () => {
    const loadRecord = vi.fn().mockRejectedValueOnce(new Error('Offline')).mockResolvedValueOnce({
      id: 'cust_1',
      name: 'Recovered customer',
    });
    renderPeek(loadRecord);
    toggle();
    expect((await screen.findByRole('alert')).textContent).toContain('Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Recovered customer')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('dialog', { name: 'Customer preview' }));
  });

  it('loads and displays referenced record summary on click and closes on Escape', async () => {
    const loadRecord = vi.fn().mockResolvedValue({
      id: 'cust_1',
      name: 'Acme Logistics',
      status: 'vip',
      city: 'Cairo',
      type: 'walk_in',
      total: 1500,
      currency: 'USD',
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
    expect(screen.getByText('Walk in')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('dialog', { name: 'Customer preview' }));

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

  it('keeps each company’s previews apart and re-reads one after a write', async () => {
    let city = 'Cairo';
    const loadRecord = vi.fn(async () => ({ id: 'cust_1', name: 'Acme', city }));
    act(() => connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'acct-1'));
    renderPeek(loadRecord);
    toggle();
    expect(await screen.findByText('Cairo')).toBeTruthy();
    toggle();

    // The same id in another company is another record: never shown from c1's read.
    city = 'Giza';
    act(() => connectErpWorkspace({ tenantId: 't1', companyId: 'c2' }, 'acct-1'));
    toggle();
    expect(await screen.findByText('Giza')).toBeTruthy();
    expect(screen.queryByText('Cairo')).toBeNull();
    toggle();
    expect(loadRecord).toHaveBeenCalledTimes(2);

    // A write elsewhere invalidates cached reads: the next peek reads afresh.
    city = 'Alexandria';
    act(() => invalidateErpResources('entity:Customer:'));
    toggle();
    expect(await screen.findByText('Alexandria')).toBeTruthy();
    expect(loadRecord).toHaveBeenCalledTimes(3);
  });
});

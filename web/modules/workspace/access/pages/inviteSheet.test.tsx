/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { InviteSheet } from './InviteSheet';

const mocks = vi.hoisted(() => ({
  authMode: 'workspace' as 'workspace' | 'linearbits',
  callErpFunction: vi.fn(),
  invalidateErpResources: vi.fn(),
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => mocks.callErpFunction(...args),
  listEntities: vi.fn().mockResolvedValue({ items: [], total: 0 }),
}));
const EMPTY_BRANCHES: readonly string[] = [];
const EMPTY_ROLES: readonly never[] = [];
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: EMPTY_ROLES, loading: false, error: null }),
  invalidateErpResources: (...args: unknown[]) => mocks.invalidateErpResources(...args),
}));
vi.mock('@erp/hooks/useRoleView', () => ({
  useOwnBranches: () => EMPTY_BRANCHES,
}));
vi.mock('../lib/authMode', () => ({
  useErpAuthMode: () => mocks.authMode,
}));

beforeEach(() => {
  mocks.authMode = 'workspace';
  mocks.callErpFunction.mockReset();
  mocks.invalidateErpResources.mockReset();
  mocks.callErpFunction.mockResolvedValue({ setup_email_sent: false, pin_set: true });
});
afterEach(cleanup);

describe('InviteSheet', () => {
  it('applies a side-column role preset and creates a cashier with password, employee profile, and POS PIN', async () => {
    const onClose = vi.fn();
    render(
      <MemoryRouter>
        <InviteSheet
          state={{ kind: 'form' }}
          callerRole="tenant_admin"
          companyId="co-noor"
          canInvite
          onClose={onClose}
          onInvited={vi.fn()}
        />
      </MemoryRouter>,
    );

    // Side-column template rail renders role starter templates.
    fireEvent.click(screen.getByRole('button', { name: /POS Cashier/i }));

    // Person tab fields pre-filled by template.
    expect((screen.getByLabelText('Job title') as HTMLInputElement).value).toBe('POS Cashier');
    expect((screen.getByLabelText('Department') as HTMLInputElement).value).toBe('Sales & POS');

    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'sara@noorshop.lb' } });
    fireEvent.change(screen.getByLabelText('Full name'), { target: { value: 'Sara Cashier' } });

    // Move to Roles & Sign-in tab.
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    fireEvent.click(screen.getByRole('button', { name: /Generate/i }));
    const pw = (screen.getByLabelText(/^Initial password/i) as HTMLInputElement).value;
    expect(pw.length).toBeGreaterThanOrEqual(12);

    fireEvent.change(screen.getByLabelText(/POS till PIN/i), { target: { value: '4829' } });
    fireEvent.click(screen.getByRole('button', { name: /Add person/i }));

    await waitFor(() => expect(mocks.callErpFunction).toHaveBeenCalledTimes(1));
    expect(mocks.callErpFunction).toHaveBeenCalledWith(
      'createUserWithDetails',
      expect.objectContaining({
        email: 'sara@noorshop.lb',
        full_name: 'Sara Cashier',
        position: 'POS Cashier',
        department_name: 'Sales & POS',
        password: pw,
        pos_role: 'cashier',
        pos_pin: '4829',
        company_id: 'co-noor',
        roles: [expect.objectContaining({ role_type: 'cashier' })],
      }),
    );
    expect(onClose).toHaveBeenCalled();
  });

  it('rejects a short POS PIN before submitting', async () => {
    render(
      <MemoryRouter>
        <InviteSheet
          state={{ kind: 'form' }}
          callerRole="company_admin"
          companyId="co-totsy"
          canInvite
          onClose={vi.fn()}
          onInvited={vi.fn()}
        />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: /POS Cashier/i }));
    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'badpin@totsy.lb' } });
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    fireEvent.change(screen.getByLabelText(/POS till PIN/i), { target: { value: '12' } });
    fireEvent.click(screen.getByRole('button', { name: /Add person/i }));

    expect(await screen.findByText(/4 to 8 digits/i)).toBeTruthy();
    expect(mocks.callErpFunction).not.toHaveBeenCalled();
  });
});

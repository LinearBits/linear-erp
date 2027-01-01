/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn(), toast: vi.fn() }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

vi.mock('@erp-platform/api/useErpResource', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/useErpResource')>()),
  invalidateErpResources: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({
    data: {
      enabledModules: new Set<string>(),
      companies: [],
      permissions: null,
      authMode: 'standalone',
    },
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
  }),
}));

import { InviteSheet } from './InviteSheet';

beforeEach(() => {
  mocks.call.mockReset();
  mocks.toast.mockReset();
});
afterEach(cleanup);

async function addPerson() {
  const onClose = vi.fn();
  render(
    <MemoryRouter>
      <InviteSheet
        state={{ kind: 'form' }}
        callerRole="tenant_admin"
        companyId="c1"
        canInvite
        onClose={onClose}
        onInvited={vi.fn()}
      />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'grace@shop.example' } });
  fireEvent.click(screen.getByRole('button', { name: /Next: Roles & Branches/ }));
  fireEvent.click(screen.getByRole('checkbox', { name: /^Cashier/ }));
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Invite' }));
  });
  return onClose;
}

describe('adding a person who signs in with a workspace password', () => {
  it('says the setup email went out when the server sent it', async () => {
    mocks.call.mockResolvedValue({ user: { id: 'u-9' }, setup_email_sent: true });
    const onClose = await addPerson();
    expect(mocks.call).toHaveBeenCalledWith(
      'createUserWithDetails',
      expect.objectContaining({ email: 'grace@shop.example', company_id: 'c1' }),
    );
    expect(mocks.toast).toHaveBeenCalledWith(
      'grace@shop.example is in. They get an email to set up their sign-in.',
      'success',
    );
    expect(onClose).toHaveBeenCalled();
  });

  it('warns when no setup email could be sent', async () => {
    mocks.call.mockResolvedValue({ user: { id: 'u-9' }, setup_email_sent: false });
    await addPerson();
    const [message, tone] = mocks.toast.mock.calls[0] ?? [];
    expect(tone).toBe('warn');
    expect(message).toMatch(/no setup email could be sent/);
  });
});

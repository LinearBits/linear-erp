// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PersonAccountActions } from './PersonAccountActions';

const { callErpFunction } = vi.hoisted(() => ({
  callErpFunction: vi.fn<(name: string, body: Record<string, unknown>) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const ALL = { canChangeStatus: true, canResetMfa: true, canDelete: true };

function show(status: string, rights = ALL, onChanged = vi.fn()) {
  render(
    <MemoryRouter>
      <PersonAccountActions
        userId="u-7"
        name="Ana"
        status={status}
        rights={rights}
        onChanged={onChanged}
      />
    </MemoryRouter>,
  );
  return onChanged;
}

async function confirm(button: RegExp, label: RegExp) {
  fireEvent.click(screen.getByRole('button', { name: button }));
  const dialog = await screen.findByRole('alertdialog');
  fireEvent.click(within(dialog).getByRole('button', { name: label }));
}

afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
});

describe('PersonAccountActions', () => {
  it('deactivates an active login by suspending it', async () => {
    callErpFunction.mockResolvedValue({});
    const onChanged = show('active');
    await confirm(/^deactivate$/i, /^deactivate$/i);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('updateUser', {
        user_id: 'u-7',
        status: 'suspended',
      }),
    );
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
  });

  it('reactivates a suspended login', async () => {
    callErpFunction.mockResolvedValue({});
    show('suspended');
    expect(screen.queryByRole('button', { name: /^deactivate$/i })).toBeNull();
    await confirm(/^reactivate$/i, /^reactivate$/i);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('updateUser', {
        user_id: 'u-7',
        status: 'active',
      }),
    );
  });

  it('resets two-step sign-in and deletes the login', async () => {
    callErpFunction.mockResolvedValue({});
    show('active');
    await confirm(/turn off two-step sign-in/i, /turn off two-step sign-in/i);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('resetUserMFA', { user_id: 'u-7' }),
    );
    fireEvent.click(screen.getByRole('button', { name: /^delete login$/i }));
    const dialog = await screen.findByRole('alertdialog');
    const remove = within(dialog).getByRole<HTMLButtonElement>('button', { name: 'Delete login' });
    expect(remove.disabled).toBe(true);
    fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'Ana' } });
    fireEvent.click(remove);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('deleteUser', { user_id: 'u-7' }),
    );
  });

  it('offers only what the viewer may do', () => {
    show('active', { canChangeStatus: false, canResetMfa: false, canDelete: false });
    expect(screen.queryAllByRole('button')).toHaveLength(0);
  });
});

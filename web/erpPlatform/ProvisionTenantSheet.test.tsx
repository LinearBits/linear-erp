/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const provisionNewTenant = vi.fn(async (_payload: unknown) => ({ tenant_id: 't-new' }));
vi.mock('./api/platformApi', () => ({
  checkTenantHostAvailability: vi.fn(),
  provisionNewTenant: (payload: unknown) => provisionNewTenant(payload),
}));
vi.mock('./api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));

import { ProvisionTenantSheet } from './ProvisionTenantSheet';

afterEach(cleanup);

describe('ProvisionTenantSheet', () => {
  it('provisions a workspace only for a named owner', async () => {
    const onClose = vi.fn();
    render(<ProvisionTenantSheet open onClose={onClose} />);
    fireEvent.change(screen.getByPlaceholderText(/spice house market/i), {
      target: { value: 'Spice House' },
    });
    fireEvent.change(screen.getByPlaceholderText('spicehouse'), {
      target: { value: 'spicehouse' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Next: Industry & Region/i }));
    const submit = screen.getByRole('button', { name: /provision workspace/i });
    expect(submit).toHaveProperty('disabled', true);

    fireEvent.click(screen.getByRole('button', { name: /Back/i }));
    fireEvent.change(screen.getByPlaceholderText('owner@example.com'), {
      target: { value: ' Owner@Example.com ' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Next: Industry & Region/i }));
    expect(screen.getByRole('button', { name: /provision workspace/i })).toHaveProperty(
      'disabled',
      false,
    );
    fireEvent.click(screen.getByRole('button', { name: /provision workspace/i }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(provisionNewTenant).toHaveBeenCalledWith(
      expect.objectContaining({ store_name: 'Spice House', owner_email: 'owner@example.com' }),
    );
  });

  it('asks before discarding what was typed, then starts empty', () => {
    const onClose = vi.fn();
    render(<ProvisionTenantSheet open onClose={onClose} />);
    const name = () => screen.getByPlaceholderText(/spice house market/i);
    const cancel = () =>
      fireEvent.click(
        within(screen.getByRole('dialog', { name: 'Provision new tenant workspace' })).getByRole(
          'button',
          { name: 'Cancel' },
        ),
      );
    const ask = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.change(name(), { target: { value: 'Spice House' } });
    cancel();
    fireEvent.click(ask().getByRole('button', { name: 'Keep editing' }));
    expect(onClose).not.toHaveBeenCalled();
    expect(name()).toHaveProperty('value', 'Spice House');

    cancel();
    fireEvent.click(ask().getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(name()).toHaveProperty('value', '');
    cancel();
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

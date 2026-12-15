/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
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
    const submit = screen.getByRole('button', { name: /provision workspace/i });
    expect(submit).toHaveProperty('disabled', true);

    fireEvent.change(screen.getByPlaceholderText('owner@example.com'), {
      target: { value: ' Owner@Example.com ' },
    });
    expect(submit).toHaveProperty('disabled', false);
    fireEvent.click(submit);

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(provisionNewTenant).toHaveBeenCalledWith(
      expect.objectContaining({ store_name: 'Spice House', owner_email: 'owner@example.com' }),
    );
  });
});

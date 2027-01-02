/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  provisionErpWorkspace: vi.fn(),
  checkTenantHostAvailability: vi.fn(),
  sendJson: vi.fn(),
}));

vi.mock('@erp/platform/bridgeApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/platform/bridgeApi')>()),
  provisionErpWorkspace: mocks.provisionErpWorkspace,
}));

vi.mock('@erp/platform/publicApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/platform/publicApi')>()),
  checkTenantHostAvailability: mocks.checkTenantHostAvailability,
}));

vi.mock('@erp-platform/api/http', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/http')>()),
  sendJson: mocks.sendJson,
}));

import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { STARTER_OPTIONAL_MODULES } from './CreateWorkspaceModulesSection';
import { CreateWorkspaceSheet } from './CreateWorkspaceSheet';

function selectedModuleButtons() {
  return within(screen.getByRole('group', { name: 'Optional starter modules' })).getAllByRole(
    'button',
    { pressed: true },
  );
}

describe('CreateWorkspaceSheet', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    resetErpResourcesForTests();
    mocks.checkTenantHostAvailability.mockResolvedValue({ available: true });
    mocks.provisionErpWorkspace.mockResolvedValue({
      tenantId: 'tenant-1',
      companyId: 'company-1',
      storeName: 'Acme Trading',
    });
  });

  afterEach(cleanup);

  it('updates live preview, country presets, and subdomain sync as fields change', () => {
    render(
      <CreateWorkspaceSheet
        open
        onClose={vi.fn()}
        baseDomain="linearbits.com"
        ownedCount={1}
        maxOwned={5}
        onCreated={vi.fn()}
      />,
    );

    expect(screen.getByRole('dialog', { name: 'New workspace' })).toBeTruthy();
    expect(screen.getByText('1 / 5')).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Business name'), {
      target: { value: 'Nile Roasters' },
    });
    expect(screen.getByLabelText<HTMLInputElement>('Workspace subdomain').value).toBe(
      'nile-roasters',
    );
    expect(screen.getByText('nile-roasters.linearbits.com')).toBeTruthy();

    // Editing subdomain manually switches badge to custom and reveals Sync
    fireEvent.change(screen.getByLabelText('Workspace subdomain'), {
      target: { value: 'nile-hq' },
    });
    expect(screen.getByText('custom')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Sync' }));
    expect(screen.getByLabelText<HTMLInputElement>('Workspace subdomain').value).toBe(
      'nile-roasters',
    );

    // Step to Region & Tax and quick-fill Egypt -> resolves EGP, Africa/Cairo, and 14% standard tax live
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Egypt' }));
    expect(screen.getByText('EGP')).toBeTruthy();
    expect(screen.getByText('Africa/Cairo')).toBeTruthy();
    expect(screen.getByText('14% standard')).toBeTruthy();
  });

  it('blocks submission when live host availability reports a taken subdomain', async () => {
    mocks.checkTenantHostAvailability.mockResolvedValue({ available: false, reason: 'taken' });
    render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={vi.fn()} />);

    fireEvent.change(screen.getByLabelText('Business name'), {
      target: { value: 'Taken Co' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Egypt' }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Modules & Team/i }));

    await waitFor(() =>
      expect(screen.getByRole('tab', { name: /Identity/i }).textContent).toContain('1 error'),
    );
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Create workspace' }).disabled,
    ).toBe(true);
  });

  it('applies starter templates from the side rail and submits chosen industry and overrides', async () => {
    const onCreated = vi.fn();
    render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={onCreated} />);

    expect(screen.getByRole('button', { name: 'Hide templates' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /B2B Wholesale/i }));

    expect(screen.getByLabelText<HTMLInputElement>('Business name').value).toBe(
      'Northline Supply Co',
    );
    expect(screen.getByLabelText<HTMLInputElement>('Workspace subdomain').value).toBe(
      'northline-supply-co',
    );

    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.change(screen.getByLabelText('Company country'), { target: { value: 'Germany' } });
    fireEvent.change(screen.getByLabelText('Book currency'), { target: { value: 'usd' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Modules & Team/i }));
    expect(selectedModuleButtons()).toHaveLength(27);
    const knowledge = screen.getByRole('button', { name: /^Knowledge base/i });
    fireEvent.click(knowledge);
    fireEvent.click(knowledge);
    fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));

    await waitFor(() =>
      expect(onCreated).toHaveBeenCalledWith({ tenantId: 'tenant-1', companyId: 'company-1' }),
    );
    expect(mocks.provisionErpWorkspace).toHaveBeenCalledWith({
      storeName: 'Northline Supply Co',
      host: 'northline-supply-co',
      country: 'Germany',
      industry: 'wholesale',
      currency: 'USD',
    });
  });

  it('guards dirty edits with an inline discard confirmation instead of losing changes', () => {
    const onClose = vi.fn();
    render(<CreateWorkspaceSheet open onClose={onClose} onCreated={vi.fn()} />);

    fireEvent.change(screen.getByLabelText('Business name'), {
      target: { value: 'Draft Corp' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByText('Discard unsaved workspace details?')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(screen.getByLabelText<HTMLInputElement>('Business name').value).toBe('Draft Corp');

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('submits via Cmd/Ctrl+Enter shortcut and surfaces provisioning errors cleanly', async () => {
    mocks.provisionErpWorkspace.mockRejectedValueOnce(new Error('Workspace quota reached.'));
    render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={vi.fn()} />);

    const nameInput = screen.getByLabelText('Business name');
    fireEvent.change(nameInput, { target: { value: 'Atlas Goods' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Egypt' }));

    const countryInput = screen.getByLabelText('Company country');
    fireEvent.keyDown(countryInput, { key: 'Enter', metaKey: true });

    await waitFor(() => expect(screen.getByText('Workspace quota reached.')).toBeTruthy());
  });

  it('jumps focus via FormProgressPill and resets all fields when closed and reopened', async () => {
    const view = render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={vi.fn()} />);

    const progress = screen.getByRole('button', { name: /3 required/i });
    fireEvent.click(progress);
    expect(document.activeElement).toBe(screen.getByLabelText('Business name'));

    fireEvent.change(screen.getByLabelText('Business name'), {
      target: { value: 'Delta Trade' },
    });
    const nextProgress = screen.getByRole('button', { name: /1 required · Country/i });
    fireEvent.click(nextProgress);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByLabelText('Company country')),
    );
    fireEvent.click(screen.getByRole('tab', { name: /Modules & Team/i }));
    fireEvent.click(screen.getByRole('button', { name: /^Bookings/i }));
    expect(selectedModuleButtons()).toHaveLength(26);

    view.rerender(<CreateWorkspaceSheet open={false} onClose={vi.fn()} onCreated={vi.fn()} />);
    view.rerender(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={vi.fn()} />);
    expect(screen.getByLabelText<HTMLInputElement>('Business name').value).toBe('');
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    expect(screen.getByLabelText<HTMLInputElement>('Company country').value).toBe('');
    fireEvent.click(screen.getByRole('tab', { name: /Modules & Team/i }));
    expect(selectedModuleButtons()).toHaveLength(27);
  });

  it('submits an explicit empty list when every optional module is deselected', async () => {
    render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Business name'), { target: { value: 'Delta Trade' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Egypt' }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Modules & Team/i }));
    for (const button of selectedModuleButtons()) fireEvent.click(button);
    fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
    await waitFor(() =>
      expect(mocks.provisionErpWorkspace).toHaveBeenCalledWith(
        expect.objectContaining({ enabledModules: [] }),
      ),
    );
  });

  it('preserves module choices across industries and steps and sends invitations', async () => {
    mocks.sendJson.mockResolvedValue({ ok: true });
    const onCreated = vi.fn();
    render(<CreateWorkspaceSheet open onClose={vi.fn()} onCreated={onCreated} />);

    fireEvent.change(screen.getByLabelText('Business name'), {
      target: { value: 'Oasis Market' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Next: Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Egypt' }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Modules & Team/i }));
    expect(selectedModuleButtons()).toHaveLength(27);
    fireEvent.click(screen.getByRole('button', { name: /^Bookings/i }));
    fireEvent.click(screen.getByRole('radio', { name: /Retail/i }));
    fireEvent.click(screen.getByRole('tab', { name: /Region & Tax/i }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Modules & Team/i }));
    expect(selectedModuleButtons()).toHaveLength(26);
    expect(screen.getByRole('button', { name: /^Bookings/i, pressed: false })).toBeTruthy();

    // Queue an initial teammate invitation
    fireEvent.change(screen.getByLabelText(/Teammate email/i), {
      target: { value: 'cashier@oasis.test' },
    });
    fireEvent.change(screen.getByLabelText('Teammate role'), {
      target: { value: 'cashier' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(screen.getByText('cashier@oasis.test')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));

    await waitFor(() =>
      expect(onCreated).toHaveBeenCalledWith({ tenantId: 'tenant-1', companyId: 'company-1' }),
    );
    expect(mocks.provisionErpWorkspace).toHaveBeenCalledWith({
      storeName: 'Oasis Market',
      host: 'oasis-market',
      country: 'Egypt',
      industry: 'retail',
      enabledModules: STARTER_OPTIONAL_MODULES.map((mod) => mod.id).filter(
        (id) => id !== 'bookings',
      ),
    });
    expect(mocks.sendJson).toHaveBeenCalledWith('/api/v1/companies/company-1/invitations', {
      method: 'POST',
      headers: {
        'X-Tenant-ID': 'tenant-1',
        'X-Company-ID': 'company-1',
      },
      body: { email: 'cashier@oasis.test', role: 'cashier' },
    });
  });
});

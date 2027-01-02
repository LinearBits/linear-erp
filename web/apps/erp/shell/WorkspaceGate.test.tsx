/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { useState } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpWorkspacesResponse } from '@erp/platform/bridgeApi';
import {
  connectErpWorkspace,
  currentSelection,
  resetErpSessionForTests,
} from '@erp-platform/api/session';

const mocks = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  platformAuthRequest: vi.fn(),
  accountId: 'user-1' as string | null,
  data: undefined as ErpWorkspacesResponse | undefined,
  error: null as string | null,
  reload: vi.fn(),
  directoryRead: vi.fn(),
  provisionErpWorkspace: vi.fn(),
  open: vi.fn(),
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return { ...actual, navigateToAppUrl: mocks.navigateToAppUrl };
});

vi.mock('@linearbits/shared/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@linearbits/shared/api/client')>();
  return { ...actual, platformAuthRequest: mocks.platformAuthRequest };
});

vi.mock('@/shell/auth/ProductAuthGate', () => ({
  ProductAuthGate: ({ title }: { title: string }) => <div>AuthGate: {title}</div>,
}));

vi.mock('@erp/platform/bridgeApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/platform/bridgeApi')>()),
  fetchErpCertifications: vi.fn().mockResolvedValue([]),
  provisionErpWorkspace: mocks.provisionErpWorkspace,
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: mocks.accountId, loading: false }),
  useErpWorkspaces: (options: { background?: boolean }) => {
    mocks.directoryRead(options);
    return {
      data: mocks.data,
      loading: false,
      error: mocks.error,
      errorStatus: mocks.error ? 403 : null,
      reload: mocks.reload,
      open: mocks.open,
    };
  },
}));

import { WorkspaceGate } from './WorkspaceGate';
import { WorkspacePicker } from './WorkspacePicker';

const EMAIL_REQUIRED = 'an email address is required to open ERP workspaces';
const EMAIL_UNVERIFIED = 'verify your email address before opening ERP workspaces';

function SeesTenant({ seen }: { readonly seen: (string | null)[] }) {
  seen.push(currentSelection()?.tenantId ?? null);
  return <div>Unified ERP Shell</div>;
}

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  resetErpSessionForTests();
  mocks.accountId = 'user-1';
  mocks.data = {
    workspaces: [],
    invitations: [],
    canCreateWorkspace: false,
    canLaunchPlatformAdmin: false,
    moduleCount: 0,
  };
  mocks.error = null;
});

afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('WorkspaceGate', () => {
  it.each(['/erp', '/'])('isolates personal module drafts across accounts at %s', (path) => {
    function PrivateDraft() {
      const [draft, setDraft] = useState('');
      return (
        <input
          aria-label="Private module draft"
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
        />
      );
    }
    const tree = () => (
      <MemoryRouter initialEntries={[path]}>
        <WorkspaceGate>
          <PrivateDraft />
        </WorkspaceGate>
      </MemoryRouter>
    );
    const view = render(tree());
    fireEvent.change(screen.getByLabelText('Private module draft'), {
      target: { value: 'First account private note' },
    });
    view.rerender(tree());
    expect(screen.getByLabelText<HTMLInputElement>('Private module draft').value).toBe(
      'First account private note',
    );
    mocks.accountId = 'user-2';
    view.rerender(tree());
    expect(screen.getByLabelText<HTMLInputElement>('Private module draft').value).toBe('');
  });

  it.each([
    { path: '/', backgroundDirectory: true, background: true },
    { path: '/?tenant=workspace-1', backgroundDirectory: true, background: false },
    { path: '/erp', backgroundDirectory: false, background: false },
  ])('sets the directory read policy for $path', ({ path, backgroundDirectory, background }) => {
    render(
      <MemoryRouter initialEntries={[path]}>
        <WorkspaceGate backgroundDirectory={backgroundDirectory}>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );

    expect(mocks.directoryRead).toHaveBeenCalledWith({ background });
  });

  it("never renders the shell under another account's open workspace", () => {
    connectErpWorkspace({ tenantId: 't-other' }, 'someone-else');
    const seen: (string | null)[] = [];
    render(
      <MemoryRouter>
        <WorkspaceGate>
          <SeesTenant seen={seen} />
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(screen.getByText('Unified ERP Shell')).toBeTruthy();
    expect(seen).not.toContain('t-other');
  });

  it('lets an account without an email through to standalone tools and says how to unlock workspaces', async () => {
    mocks.data = undefined;
    mocks.error = EMAIL_REQUIRED;
    render(
      <MemoryRouter>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(screen.getByText('Unified ERP Shell')).toBeTruthy();
    const settings = await screen.findByRole('link', { name: 'Open account settings' });
    expect(screen.queryByText(EMAIL_REQUIRED)).toBeNull();
    fireEvent.click(settings);
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith(expect.stringMatching(/\/profile$/));
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.queryByRole('link', { name: 'Open account settings' })).toBeNull();
  });

  it.each([
    { remembered: 'uk', opened: 'uk' },
    { remembered: 'closed', opened: 'us' },
  ])('reopens the remembered workspace in company $opened', ({ remembered, opened }) => {
    connectErpWorkspace({ tenantId: 'acme', companyId: remembered }, 'user-1');
    resetErpSessionForTests();
    mocks.data = {
      ...mocks.data!,
      workspaces: [
        {
          tenantId: 'acme',
          tenantName: 'Acme Group',
          erpUserId: 'user-1',
          email: 'example@example.com',
          role: 'manager',
          defaultCompanyId: 'us',
          enabledModules: [],
          companies: [
            { id: 'us', name: 'Acme US' },
            { id: 'uk', name: 'Acme UK' },
          ],
        },
      ],
    };
    render(
      <MemoryRouter>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(mocks.open).toHaveBeenCalledWith({ tenantId: 'acme', companyId: opened });
  });

  describe('a deep link naming a company', () => {
    const acme = {
      tenantId: 'acme',
      tenantName: 'Acme Group',
      erpUserId: 'user-1',
      email: 'example@example.com',
      role: 'manager',
      defaultCompanyId: 'us',
      enabledModules: [],
      companies: [
        { id: 'us', name: 'Acme US' },
        { id: 'uk', name: 'Acme UK' },
      ],
    };
    const renderAt = (search: string) => {
      window.history.replaceState(null, '', `/${search}`);
      mocks.data = { ...mocks.data!, workspaces: [acme] };
      return render(
        <MemoryRouter initialEntries={[`/${search}`]}>
          <WorkspaceGate>
            <div>Unified ERP Shell</div>
          </WorkspaceGate>
        </MemoryRouter>,
      );
    };
    afterEach(() => window.history.replaceState(null, '', '/'));

    it.each([
      { linked: 'uk', opened: 'uk' },
      { linked: 'closed', opened: 'us' },
    ])('opens company $opened for ?company=$linked', ({ linked, opened }) => {
      renderAt(`?tenant=acme&company=${linked}`);
      expect(mocks.open).toHaveBeenCalled();
      for (const [selection] of mocks.open.mock.calls) {
        expect(selection).toEqual({ tenantId: 'acme', companyId: opened });
      }
    });

    it('stays in the open company when the link names one the account cannot open', () => {
      connectErpWorkspace({ tenantId: 'acme', companyId: 'uk' }, 'user-1');
      renderAt('?tenant=acme&company=closed');
      expect(mocks.open).not.toHaveBeenCalled();
      expect(currentSelection()).toEqual({ tenantId: 'acme', companyId: 'uk' });
    });

    it('switches the open workspace to a company the link names and the account can open', () => {
      connectErpWorkspace({ tenantId: 'acme', companyId: 'uk' }, 'user-1');
      renderAt('?tenant=acme&company=us');
      expect(mocks.open).toHaveBeenCalledWith({ tenantId: 'acme', companyId: 'us' });
    });
  });

  it('shows no banner for other directory failures', () => {
    mocks.data = undefined;
    mocks.error = 'Request failed (502)';
    render(
      <MemoryRouter>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(screen.queryByRole('status')).toBeNull();
  });
});

describe('WorkspacePicker', () => {
  const workspace = {
    tenantId: 'acme',
    tenantName: 'Acme Group',
    erpUserId: 'user-1',
    email: 'example@example.com',
    role: 'manager',
    defaultCompanyId: 'us',
    enabledModules: [],
    companies: [
      { id: 'us', name: 'Acme US', currency: 'USD' },
      { id: 'uk', name: 'Acme UK', currency: 'GBP' },
    ],
  };

  function renderPicker(props: Partial<Parameters<typeof WorkspacePicker>[0]> = {}) {
    return render(
      <MemoryRouter>
        <WorkspacePicker
          response={mocks.data}
          error={null}
          loading={false}
          activeTenantId={null}
          onOpen={vi.fn()}
          onCreated={vi.fn()}
          onRetry={mocks.reload}
          {...props}
        />
      </MemoryRouter>,
    );
  }

  it('offers to resend the activation email instead of showing the raw refusal', async () => {
    mocks.platformAuthRequest.mockResolvedValue({ ok: true, status: 200, data: { ok: true } });
    renderPicker({ response: undefined, error: EMAIL_UNVERIFIED });
    const resend = await screen.findByRole('button', { name: 'Resend activation email' });
    expect(screen.getByText('Confirm your email to open company workspaces')).toBeTruthy();
    expect(screen.queryByText(EMAIL_UNVERIFIED)).toBeNull();
    fireEvent.click(resend);
    await waitFor(() => expect(screen.getByText('Sent — check your inbox.')).toBeTruthy());
    expect(mocks.platformAuthRequest).toHaveBeenCalledWith(
      '/api/auth/resend-activation',
      expect.objectContaining({ method: 'POST' }),
    );
  });

  it('keeps the plain notice for other failures', () => {
    renderPicker({ response: undefined, error: 'Request failed (502)' });
    expect(screen.getByText('Could not list your ERP workspaces')).toBeTruthy();
  });

  it('selects the unique company matched by search and leaves switching to the viewer', () => {
    const onOpen = vi.fn();
    renderPicker({
      response: { ...mocks.data!, workspaces: [workspace] },
      activeTenantId: workspace.tenantId,
      activeCompanyId: 'us',
      onOpen,
    });
    const search = screen.getByRole('searchbox', { name: 'Find a workspace or company' });
    const company = screen.getByRole<HTMLSelectElement>('combobox', {
      name: 'Company for Acme Group',
    });
    fireEvent.change(search, { target: { value: 'uk' } });
    expect(company.value).toBe('uk');
    expect(onOpen).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Switch company' }));
    expect(onOpen).toHaveBeenCalledWith({ tenantId: 'acme', companyId: 'uk' });
    fireEvent.change(search, { target: { value: 'Acme' } });
    expect(company.value).toBe('us');
  });

  it('lets the declared country drive company defaults and opens the newly provisioned company', async () => {
    const onCreated = vi.fn();
    const onOpen = vi.fn();
    mocks.provisionErpWorkspace.mockResolvedValue({
      tenantId: 'new-tenant',
      companyId: 'new-company',
    });
    renderPicker({
      response: { ...mocks.data!, canCreateWorkspace: true, canLaunchPlatformAdmin: true },
      onCreated,
      onOpen,
    });
    expect(screen.queryByRole('dialog', { name: 'New workspace' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
    const dialog = screen.getByRole('dialog', { name: 'New workspace' });
    fireEvent.change(within(dialog).getByLabelText('Business name'), {
      target: { value: 'Cairo Trading' },
    });
    expect(within(dialog).queryByRole('button', { name: 'Create workspace' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: /Next: Region & Tax/ }));
    fireEvent.change(within(dialog).getByLabelText('Company country'), {
      target: { value: 'Egypt' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Create workspace' }));
    await waitFor(() =>
      expect(onCreated).toHaveBeenCalledWith({ tenantId: 'new-tenant', companyId: 'new-company' }),
    );
    expect(mocks.provisionErpWorkspace).toHaveBeenCalledWith({
      storeName: 'Cairo Trading',
      host: 'cairo-trading',
      country: 'Egypt',
    });
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('continues in the open company and switches only when a different company is selected', async () => {
    const onOpen = vi.fn();
    renderPicker({
      response: { ...mocks.data!, workspaces: [workspace] },
      activeTenantId: 'acme',
      activeCompanyId: 'uk',
      onOpen,
    });
    const company = screen.getByRole<HTMLSelectElement>('combobox', {
      name: 'Company for Acme Group',
    });
    expect(company.value).toBe('uk');
    expect(screen.getByText('Current company: Acme UK · GBP')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
    expect(onOpen).toHaveBeenLastCalledWith({ tenantId: 'acme', companyId: 'uk' });
    fireEvent.change(company, { target: { value: 'us' } });
    fireEvent.click(screen.getByRole('button', { name: 'Switch company' }));
    expect(onOpen).toHaveBeenLastCalledWith({ tenantId: 'acme', companyId: 'us' });
    await act(async () => {});
  });

  it('finds a workspace by company name', async () => {
    renderPicker({
      response: {
        ...mocks.data!,
        workspaces: [
          workspace,
          ...['north', 'west', 'east'].map((name) => ({
            ...workspace,
            tenantId: name,
            tenantName: name,
            companies: [{ id: name, name }],
          })),
        ],
      },
    });
    const search = screen.getByRole('searchbox', { name: 'Find a workspace or company' });
    fireEvent.change(search, { target: { value: 'acme uk' } });
    expect(screen.getByRole('heading', { name: 'Acme Group' })).toBeTruthy();
    expect(screen.queryByRole('heading', { name: 'west' })).toBeNull();
    fireEvent.change(search, { target: { value: 'no matching company' } });
    expect(screen.queryByRole('heading', { name: 'Acme Group' })).toBeNull();
    await act(async () => {});
  });

  it('sets and restores document.title on the guest sign-in gate', () => {
    mocks.accountId = null;
    document.title = 'Previous title';
    const { unmount } = render(
      <MemoryRouter initialEntries={['/erp/reports/audit-log']}>
        <WorkspaceGate>
          <div>Protected ERP content</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(screen.getByText('AuthGate: Open your ERP workspace')).toBeTruthy();
    expect(document.title).toBe('Linear ERP · LinearBits');
    unmount();
    expect(document.title).toBe('Previous title');
  });

  it('sends Platform Admin to the one admin console, not the duplicate ERP route', () => {
    renderPicker({
      response: {
        workspaces: [],
        invitations: [],
        canCreateWorkspace: false,
        canLaunchPlatformAdmin: true,
        moduleCount: 0,
      },
    });
    const link = screen.getByRole('link', { name: 'Platform Admin' });
    expect(link.getAttribute('href')).toBe('/admin/erp');
    fireEvent.click(link);
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/admin/erp');
  });

  it('opens the create-workspace dialog from the toolbar and renders real account quotas when workspaces exist', () => {
    renderPicker({
      response: {
        workspaces: [workspace],
        invitations: [],
        canCreateWorkspace: true,
        ownedWorkspaceCount: 1,
        maxOwnedWorkspaces: 5,
        canLaunchPlatformAdmin: true,
        moduleCount: 14,
      },
      activeTenantId: workspace.tenantId,
      activeCompanyId: 'us',
    });
    expect(screen.getByText('Workspace summary')).toBeTruthy();
    expect(screen.getByText('1 / 5')).toBeTruthy();
    expect(screen.queryByRole('dialog', { name: 'New workspace' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'New workspace' }));
    expect(screen.getByRole('dialog', { name: 'New workspace' })).toBeTruthy();
    expect(screen.getByLabelText('Business name')).toBeTruthy();
  });
});

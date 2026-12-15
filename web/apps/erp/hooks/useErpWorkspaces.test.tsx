// @vitest-environment happy-dom
import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  connectErpWorkspace,
  currentSelection,
  resetErpSessionForTests,
} from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { useAutoWorkspaceConnect } from './useAutoWorkspaceConnect';
import { companyTimeZone, setCompanyTimeZone } from '@erp/kit/days';
import { useCompanyTimeZone, useErpCompany, useErpRole } from './useErpSession';
import { useErpCurrentWorkspace, useErpWorkspaces } from './useErpWorkspaces';

const auth = vi.hoisted(() => ({
  isAnonymous: false,
  userId: 'pad-1',
  loading: false,
  impersonating: false,
  profile: { email: 'ada@example.com', email_verified_at: '2026-10-30' as string | null },
}));
const runtime = vi.hoisted(() => ({ mounted: true }));
vi.mock('@/platform/config/useSiteConfigFeatures', () => ({
  useFeatureFlag: () => runtime.mounted,
}));
vi.mock('@/platform/session/authContext', () => ({
  useAuth: () => auth,
}));

const workspace = (tenantId: string, tenantName: string, role: string) => ({
  tenantId,
  tenantName,
  erpUserId: `erp-${tenantId}`,
  email: 'ada@example.com',
  role,
  companies: [],
  enabledModules: [],
});

/** The role each workspace's server session acts as. */
const SESSION_ROLE: Record<string, string> = { 't-owned': 'tenant_admin', 't-joined': 'manager' };

beforeEach(() => {
  auth.profile.email_verified_at = '2026-10-30';
  runtime.mounted = true;
  window.localStorage.clear();
  resetErpSessionForTests();
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const path = new URL(String(input), 'http://api.test').pathname;
    if (path === '/api/erp/workspaces') {
      return Response.json({
        workspaces: [
          workspace('t-owned', 'Nile Coffee', 'tenant_admin'),
          workspace('t-joined', 'Delta Bakery', 'manager'),
        ],
        invitations: [],
        canLaunchPlatformAdmin: true,
        canManagePlatformAdmin: false,
      });
    }
    const tenant = new Headers(init?.headers).get('X-Tenant-ID') ?? '';
    return Response.json({ data: { plugins: [], companies: [], role: SESSION_ROLE[tenant] } });
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  resetErpSessionForTests();
});

describe('the open workspace', () => {
  it("names the open workspace and the role the server signs this workspace's requests in as", async () => {
    connectErpWorkspace({ tenantId: 't-owned' }, 'pad-1');
    const { result } = renderHook(() => ({
      role: useErpRole(),
      name: useErpCurrentWorkspace()?.tenantName,
    }));
    await waitFor(() =>
      expect(result.current).toEqual({ role: 'tenant_admin', name: 'Nile Coffee' }),
    );

    act(() => connectErpWorkspace({ tenantId: 't-joined' }, 'pad-1'));
    await waitFor(() => expect(result.current).toEqual({ role: 'manager', name: 'Delta Bakery' }));
  });

  it('has no role before a workspace is open', () => {
    const { result } = renderHook(() => useErpRole());
    expect(result.current).toBeUndefined();
  });
});

describe('the workspace directory', () => {
  it('skips background discovery when the ERP runtime is unavailable', () => {
    runtime.mounted = false;
    const { result } = renderHook(() => useErpWorkspaces({ background: true }));
    expect(result.current.loading).toBe(false);
    expect(fetch).not.toHaveBeenCalled();
  });

  it('starts background discovery only after an unverified member verifies their email', async () => {
    auth.profile.email_verified_at = null;
    const { result, rerender } = renderHook(() => useErpWorkspaces({ background: true }));
    expect(result.current.loading).toBe(false);
    expect(fetch).not.toHaveBeenCalled();

    auth.profile.email_verified_at = '2026-10-30';
    rerender();
    await waitFor(() => expect(result.current.data?.workspaces).toHaveLength(2));
  });

  it('keeps a view-only platform grant view-only', async () => {
    const { result } = renderHook(() => useErpWorkspaces().data);
    await waitFor(() => expect(result.current?.canLaunchPlatformAdmin).toBe(true));
    expect(result.current?.canManagePlatformAdmin).toBe(false);
  });
});

describe('auto-connect', () => {
  it('reopens the remembered workspace in a company the account can still open', async () => {
    resetErpResourcesForTests();
    connectErpWorkspace({ tenantId: 't-owned', companyId: 'c-closed' }, 'pad-1');
    resetErpSessionForTests();
    vi.mocked(fetch).mockImplementation(async () =>
      Response.json({
        workspaces: [
          {
            ...workspace('t-owned', 'Nile Coffee', 'tenant_admin'),
            defaultCompanyId: 'c-main',
            companies: [{ id: 'c-main', name: 'Main' }],
          },
        ],
        invitations: [],
      }),
    );
    renderHook(() => useAutoWorkspaceConnect());
    await waitFor(() =>
      expect(currentSelection()).toEqual({ tenantId: 't-owned', companyId: 'c-main' }),
    );
  });
});

describe('the open company', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it('is the one the server works in when the session names none, with its time zone', async () => {
    resetErpResourcesForTests();
    vi.mocked(fetch).mockImplementation(async () =>
      Response.json({
        data: {
          plugins: [],
          companyId: 'c-landed',
          companies: [
            { id: 'c-default', name: 'Cairo', is_default: true, timezone: 'Africa/Cairo' },
            { id: 'c-landed', name: 'Tokyo', timezone: 'Asia/Tokyo' },
          ],
        },
      }),
    );
    connectErpWorkspace({ tenantId: 't-owned' }, 'pad-1');
    const { result } = renderHook(() => {
      useCompanyTimeZone();
      return useErpCompany()?.id;
    });
    await waitFor(() => expect(result.current).toBe('c-landed'));
    expect(companyTimeZone()).toBe('Asia/Tokyo');

    act(() => connectErpWorkspace({ tenantId: 't-owned', companyId: 'c-default' }, 'pad-1'));
    await waitFor(() => expect(result.current).toBe('c-default'));
    expect(companyTimeZone()).toBe('Africa/Cairo');
  });
});

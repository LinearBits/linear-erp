/**
 * @vitest-environment happy-dom
 */
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_SITE_CONFIG } from '@/lib/siteConfig';
import { writeSignedInHint } from '@/store/auth/signedInHint';
import { NATIVE_PLATFORM_MODULES } from '@/lib/navigation/platformModules';
import { resetErpSessionForTests } from '@erp-platform/api/session';

const careerJobs = NATIVE_PLATFORM_MODULES.find((m) => m.id === 'career-jobs')!;

const mocks = vi.hoisted(() => ({
  auth: null as null | {
    isAnonymous: boolean;
    impersonating: boolean;
    loading: boolean;
    authUnavailable: boolean;
    profile: { admin_role?: string } | null;
  },
  jobsCustomers: true,
}));

vi.mock('@/platform/session/authContext', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/platform/session/authContext')>();
  return { ...actual, useAuthOptional: () => mocks.auth };
});

vi.mock('@/platform/config/siteConfigContext', () => ({
  useSiteConfig: () => ({
    config: {
      ...DEFAULT_SITE_CONFIG,
      featureFlags: { ...DEFAULT_SITE_CONFIG.featureFlags, jobs_customers: mocks.jobsCustomers },
    },
    configTrusted: true,
  }),
}));

import { useErpViewerAccess } from './useErpViewerAccess';

const guest = {
  isAnonymous: true,
  impersonating: false,
  loading: false,
  authUnavailable: false,
  profile: null,
};
const admin = {
  isAnonymous: false,
  impersonating: false,
  loading: false,
  authUnavailable: false,
  profile: { admin_role: 'admin' },
};

describe('useErpViewerAccess', () => {
  beforeEach(() => {
    localStorage.clear();
    writeSignedInHint(false);
    resetErpSessionForTests();
    mocks.auth = null;
    mocks.jobsCustomers = true;
  });

  it('lets guests see Linear Jobs while Jobs is open to everyone', () => {
    mocks.auth = guest;
    const { result } = renderHook(() => useErpViewerAccess());
    expect(result.current.isGuest).toBe(true);
    expect(result.current.canViewModule(careerJobs)).toBe(true);
  });

  it('hides Linear Jobs from guests during the admin-only preview, not from admins', () => {
    mocks.jobsCustomers = false;
    mocks.auth = guest;
    const guestView = renderHook(() => useErpViewerAccess());
    expect(guestView.result.current.canViewModule(careerJobs)).toBe(false);

    mocks.auth = admin;
    const adminView = renderHook(() => useErpViewerAccess());
    expect(adminView.result.current.canViewModule(careerJobs)).toBe(true);
  });

  it('offers the admin console only to admins acting as themselves', () => {
    mocks.auth = admin;
    expect(renderHook(() => useErpViewerAccess()).result.current.canOpenAdmin).toBe(true);

    mocks.auth = { ...admin, impersonating: true };
    expect(renderHook(() => useErpViewerAccess()).result.current.canOpenAdmin).toBe(false);

    mocks.auth = guest;
    expect(renderHook(() => useErpViewerAccess()).result.current.canOpenAdmin).toBe(false);
  });

  it('tells a module a company workspace would add from one the viewer may never open', () => {
    mocks.auth = { ...admin, profile: {} };
    const companyOnly = { ...careerJobs, scope: 'workspace' as const };
    const view = renderHook(() => useErpViewerAccess()).result.current;
    expect(view.isPersonalMode).toBe(true);
    expect(view.canViewModule(companyOnly)).toBe(false);
    expect(view.needsCompanyWorkspace(companyOnly)).toBe(true);
    expect(view.needsCompanyWorkspace(careerJobs)).toBe(false);
    expect(view.needsCompanyWorkspace({ ...companyOnly, access: 'admin' })).toBe(false);
  });

  it('keeps member chrome while a signed-in session is still settling', () => {
    mocks.auth = { ...guest, loading: true };
    expect(renderHook(() => useErpViewerAccess()).result.current.isGuest).toBe(true);

    writeSignedInHint(true, 'user-1');
    const settling = renderHook(() => useErpViewerAccess()).result.current;
    expect(settling.isGuest).toBe(false);
  });

  it('hides admin access while impersonating a member even if the underlying profile is an admin', () => {
    mocks.auth = { ...admin, impersonating: false };
    expect(
      renderHook(() => useErpViewerAccess()).result.current.canViewModule({
        ...careerJobs,
        access: 'admin',
      }),
    ).toBe(true);

    mocks.auth = { ...admin, impersonating: true };
    const impersonated = renderHook(() => useErpViewerAccess()).result.current;
    expect(impersonated.canViewModule({ ...careerJobs, access: 'admin' })).toBe(false);
    expect(
      impersonated.canViewPage(careerJobs, {
        title: 'Admin Gate',
        path: '/p',
        access: 'admin',
        load: async () => ({ default: () => null }),
      }),
    ).toBe(false);
  });
});

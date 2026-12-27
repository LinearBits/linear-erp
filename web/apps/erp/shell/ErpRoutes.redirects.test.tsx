/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  erp: true,
}));

const navMock = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/navigation/appRoute')>()),
  navigateToAppUrl: navMock.navigateToAppUrl,
}));

vi.mock('@/platform/config/siteConfigContext', () => ({
  useSiteConfig: () => ({
    config: { featureFlags: { erp: state.erp } },
    settled: true,
    configTrusted: true,
  }),
}));

vi.mock('@erp/shell/WorkspaceGate', () => ({
  WorkspaceGate: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock('@erp/shell/ErpLayout', () => ({
  ErpLayout: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isPersonalMode: true,
    canViewModule: () => true,
    canViewPage: () => true,
  }),
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: 'user-1', loading: false }),
  useErpWorkspaces: () => ({ data: undefined, loading: false, error: null, reload: vi.fn() }),
}));
vi.mock('@erp/shell/public/PublicSitePages', () => {
  const page = (name: string) => () => <h1>{name}</h1>;
  return {
    PublicHomePage: page('Public home'),
    PublicProductOverviewPage: page('Product'),
    PublicModulePage: page('Module'),
    ErpFeatureRedirect: page('Feature redirect'),
    PublicPricingPage: page('Pricing'),
    PublicSolutionPage: page('Solution'),
    PublicLegalPage: page('Legal'),
  };
});
vi.mock('@erp/shell/public/GuestFlowsPages', () => {
  const page = (name: string) => () => <h1>{name}</h1>;
  return {
    InterviewGuestPage: page('Interview guest'),
    WorkflowSharePage: page('Workflow share'),
    AcceptInvitePage: page('Accept invite'),
    TenantOnboardingPage: page('Tenant onboarding'),
    PublicCustomerSignupPage: page('Customer signup'),
  };
});
vi.mock('@memory/palaces/pages/PalacesPage', () => ({
  default: () => <h1>Palaces page</h1>,
}));

import { ErpRouterShell } from './ErpRouterShell';

function open(url: string) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="*" element={<ErpRouterShell />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('/erp without the ERP runtime', () => {
  const fetchSpy = vi.spyOn(globalThis, 'fetch');

  beforeEach(() => {
    state.erp = false;
    fetchSpy.mockReset();
    navMock.navigateToAppUrl.mockReset();
  });
  afterEach(cleanup);
  afterAll(() => fetchSpy.mockRestore());

  it('keeps the public site open', async () => {
    open('/erp/pricing');
    expect(await screen.findByRole('heading', { name: 'Pricing' })).toBeTruthy();
  });

  it('explains that company onboarding is not available yet', async () => {
    open('/erp/onboarding');
    expect(await screen.findByText("Company ERP onboarding isn't available yet")).toBeTruthy();
    expect(screen.queryByRole('heading', { name: 'Tenant onboarding' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Explore Linear ERP' })).toBeTruthy();
  });

  it('opens guest flows unchanged while the runtime is mounted', async () => {
    state.erp = true;
    open('/erp/onboarding');
    expect(await screen.findByRole('heading', { name: 'Tenant onboarding' })).toBeTruthy();
  });

  it('redirects legacy /erp/palaces and /erp/big-o-city paths into Learn Memory System', async () => {
    open('/erp/palaces');
    await waitFor(() =>
      expect(navMock.navigateToAppUrl).toHaveBeenCalledWith('/learn/memory/worlds', {
        replace: true,
      }),
    );
    cleanup();
    open('/erp/big-o-city/rooms');
    await waitFor(() =>
      expect(navMock.navigateToAppUrl).toHaveBeenCalledWith('/learn/memory/worlds/rooms', {
        replace: true,
      }),
    );
    expect(screen.queryByText(/isn't available yet/)).toBeNull();
  });

  it('fails company modules closed without calling the ERP API', async () => {
    open('/erp/sales');
    expect(await screen.findByText("Sales isn't available yet")).toBeTruthy();
    cleanup();
    open('/erp/workspaces');
    expect(await screen.findByText("Company workspaces isn't available yet")).toBeTruthy();
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

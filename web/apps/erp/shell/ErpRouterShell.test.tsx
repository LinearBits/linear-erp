// @vitest-environment happy-dom

import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation, useParams } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  accountId: null as string | null,
  accountLoading: false,
  runtimeMounted: true,
  configTrusted: true,
}));

vi.mock('@/platform/config/siteConfigContext', () => ({
  useSiteConfig: () => ({ settled: true, configTrusted: state.configTrusted }),
}));
vi.mock('@erp/shell/moduleRegistry', () => ({
  ERP_MODULES: [],
  loadLogicFlowDialog: async () => ({ default: () => null }),
  loadSharedWorkflowPage: async () => ({
    default: function SharedWorkflowFixture() {
      const { token } = useParams();
      return <h1>Shared workflow {token}</h1>;
    },
  }),
  loadPosTerminalPage: async () => ({
    default: function PosTerminalFixture() {
      return <h1>POS Terminal</h1>;
    },
  }),
  loadPosCustomerScreenPage: async () => ({
    default: function PosCustomerScreenFixture() {
      return <h1>Customer screen</h1>;
    },
  }),
}));
vi.mock('@erp/shell/ErpLayout', () => ({ ErpLayout: () => null }));
vi.mock('@erp/shell/ErpRoutes', () => ({ ErpRoutes: () => null }));
vi.mock('@erp/shell/WorkspaceGate', () => ({
  WorkspaceGate: () => {
    const loc = useLocation();
    return <h1 data-path={loc.pathname}>Workspace gate {loc.pathname}</h1>;
  },
}));
vi.mock('@erp/shell/erpRuntime', () => ({
  useErpRuntimeMounted: () => state.runtimeMounted,
  useWorkspaceCreation: () => ({ selfServe: false, canCreate: false }),
  ErpRuntimeUnavailable: ({ feature }: { feature: string }) => <h1>{feature} unavailable</h1>,
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: state.accountId, loading: state.accountLoading }),
}));
vi.mock('@/platform/session/authContext', () => {
  const getAuth = () => ({
    userId: state.accountId,
    profile: state.accountId ? { email: 'member@linearbits.com', displayName: 'Member' } : null,
    isAnonymous: !state.accountId,
    loading: state.accountLoading,
    signOut: vi.fn(),
    authCallbackError: null,
    clearAuthCallbackError: vi.fn(),
  });
  return {
    useAuth: getAuth,
    useAuthOptional: getAuth,
  };
});
vi.mock('@/shell/auth/AuthButton', () => ({
  AuthButton: () => (
    <button tabIndex={0} type="button">
      Account menu
    </button>
  ),
}));
vi.mock('@/platform/config/useSiteConfigFeatures', () => ({
  useFeatureFlag: () => true,
  useFeatureFlagReader: () => () => true,
  useFeatureGate: () => true,
  useSiteContactEmail: () => 'hello@example.com',
}));

import { ErpRouterShell } from './ErpRouterShell';

function LocationProbe() {
  const loc = useLocation();
  return <output data-testid="loc">{`${loc.pathname}${loc.hash}`}</output>;
}

beforeEach(() => {
  state.accountId = null;
  state.accountLoading = false;
  state.runtimeMounted = true;
  state.configTrusted = true;
});

afterEach(cleanup);

function open(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <LocationProbe />
      <Routes>
        <Route path="*" element={<ErpRouterShell />} />
      </Routes>
    </MemoryRouter>,
  );
}

it.each(['/erp/workflow/shared/demo-token', '/erp/workflow/share/demo-token'])(
  'opens the shared workflow outside the workspace gate at %s',
  async (path) => {
    open(path);
    expect(await screen.findByRole('heading', { name: 'Shared workflow demo-token' })).toBeTruthy();
  },
);

it.each([
  ['/erp/pos/terminal', 'POS Terminal'],
  ['/erp/pos/pair', 'POS Terminal'],
  ['/erp/pos/customer-screen?register=reg-1', 'Customer screen'],
])('opens %s without an account', async (path, name) => {
  open(path);
  expect(await screen.findByRole('heading', { name })).toBeTruthy();
});

it('opens the till while the server is out of reach, and closes it only on the server’s word', async () => {
  state.runtimeMounted = false;
  state.configTrusted = false;
  open('/erp/pos/terminal');
  expect(await screen.findByRole('heading', { name: 'POS Terminal' })).toBeTruthy();
  cleanup();
  state.configTrusted = true;
  open('/erp/pos/terminal');
  expect(await screen.findByRole('heading', { name: 'POS terminal unavailable' })).toBeTruthy();
});

it('keeps the workflow designer behind the workspace gate', async () => {
  open('/erp/workflow/canvas/demo-workflow');
  expect(
    await screen.findByRole('heading', {
      name: 'Workspace gate /erp/workflow/canvas/demo-workflow',
    }),
  ).toBeTruthy();
});

it('redirects signed-in members visiting /erp straight to /erp/workspace', async () => {
  state.accountId = 'member-1';
  open('/erp');
  expect(
    await screen.findByRole('heading', { name: 'Workspace gate /erp/workspace' }),
  ).toBeTruthy();
  expect(screen.getByTestId('loc').textContent).toBe('/erp/workspace');
});

it('keeps /erp/site accessible for signed-in members without demo clutter', async () => {
  state.accountId = 'member-1';
  open('/erp/site');
  expect(
    await screen.findByRole('heading', {
      name: /Decisions change dynamically\. Operations stay in sync\./i,
    }),
  ).toBeTruthy();
  expect(screen.queryByRole('button', { name: /Request a demo/i })).toBeNull();
});

it('redirects legacy /erp/features/:slug routes to the owning Level 3 module anchor', async () => {
  open('/erp/features/split-tender-payments');
  expect(await screen.findByRole('heading', { name: 'Point of Sale' })).toBeTruthy();
  expect(screen.getByTestId('loc').textContent).toBe(
    '/erp/product/pos#feature-split-tender-payments',
  );
});

it('redirects /erp/features to /erp/product', async () => {
  open('/erp/features');
  expect(
    await screen.findByRole('heading', { name: /^All \d+ Linear ERP module groups$/ }),
  ).toBeTruthy();
  expect(screen.getByTestId('loc').textContent).toBe('/erp/product');
});

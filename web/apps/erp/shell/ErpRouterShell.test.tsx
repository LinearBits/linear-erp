// @vitest-environment happy-dom

import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, useParams } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { ErpRouterShell } from './ErpRouterShell';

vi.mock('@/platform/config/siteConfigContext', () => ({
  useSiteConfig: () => ({ settled: true }),
}));
vi.mock('@erp/shell/moduleRegistry', () => ({
  ERP_MODULES: [],
  loadSharedWorkflowPage: async () => ({
    default: function SharedWorkflowFixture() {
      const { token } = useParams();
      return <h1>Shared workflow {token}</h1>;
    },
  }),
}));
vi.mock('@erp/shell/ErpLayout', () => ({ ErpLayout: () => null }));
vi.mock('@erp/shell/ErpRoutes', () => ({ ErpRoutes: () => null }));
vi.mock('@erp/shell/WorkspaceGate', () => ({ WorkspaceGate: () => <h1>Sign in to ERP</h1> }));
vi.mock('@erp/shell/erpRuntime', () => ({
  useErpRuntimeMounted: () => true,
  useWorkspaceCreation: () => ({ selfServe: false, canCreate: false }),
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: null, loading: false }),
}));

afterEach(cleanup);

function open(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <ErpRouterShell />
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

it('keeps the workflow designer behind the workspace gate', async () => {
  open('/erp/workflow/canvas/demo-workflow');
  expect(await screen.findByRole('heading', { name: 'Sign in to ERP' })).toBeTruthy();
});

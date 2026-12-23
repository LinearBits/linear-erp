/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { BoxesIcon } from 'lucide-react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

function DraftPage() {
  const [draft, setDraft] = useState('');
  return <input aria-label="Draft" value={draft} onChange={(e) => setDraft(e.target.value)} />;
}

const testModule = vi.hoisted(() => ({ current: null as unknown }));

vi.mock('./moduleRegistry', () => ({
  get ERP_MODULES() {
    return [testModule.current];
  },
  moduleNeedsErpRuntime: () => false,
}));
vi.mock('./moduleMenu', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./moduleMenu')>()),
  isErpModuleEnabled: () => true,
}));
vi.mock('./erpRuntime', () => ({
  useErpRuntimeMounted: () => true,
  ErpRuntimeUnavailable: () => null,
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({ canViewModule: () => true, canViewPage: () => true }),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useCompanyTimeZone: () => undefined,
  useErpBootstrap: () => ({
    data: { enabledModules: new Set<string>(), companies: [], permissions: null, role: undefined },
    error: null,
    errorStatus: null,
    loading: false,
    reload: () => undefined,
  }),
  useErpCan: () => () => true,
}));

import { ErpRoutes } from './ErpRoutes';

testModule.current = {
  id: 'testmod',
  title: 'Test module',
  category: 'operations',
  icon: BoxesIcon,
  pages: [{ path: 'draft', title: 'Draft', load: async () => ({ default: DraftPage }) }],
} as unknown as PlatformModule;

beforeEach(() => resetErpSessionForTests());
afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('ErpRoutes workspace scope', () => {
  it('starts the open screen afresh when the company changes', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    render(
      <MemoryRouter initialEntries={['/erp/testmod/draft']}>
        <Routes>
          <Route path="/erp/*" element={<ErpRoutes />} />
        </Routes>
      </MemoryRouter>,
    );
    const input = (await screen.findByLabelText('Draft')) as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'typed in company one' } });
    expect((screen.getByLabelText('Draft') as HTMLInputElement).value).toBe('typed in company one');

    act(() => connectErpWorkspace({ tenantId: 't-1', companyId: 'c-2' }, 'pad-1'));
    const after = (await screen.findByLabelText('Draft')) as HTMLInputElement;
    expect(after.value).toBe('');
  });
});

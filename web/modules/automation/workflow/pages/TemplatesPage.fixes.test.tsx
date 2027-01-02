// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowTemplate } from '../lib/templates';

const mocks = vi.hoisted(() => ({
  invalidate: vi.fn(),
  installTemplate: vi.fn().mockResolvedValue(undefined),
  reads: {
    'workflow:templates': {
      data: [
        {
          id: 'platform-wf:restock',
          name: 'Daily Digest',
          description: 'Sends summary',
          tags: ['operations'],
          trigger: 'manual',
          source: 'platform',
          steps: [],
          settings: [],
          settingTexts: { description: '', steps: {}, roles: {} },
          stored: { icon: '', tags: [], nodes: [], edges: [] },
        } satisfies WorkflowTemplate,
      ],
    },
    'workflow:automation-catalog': {
      data: {
        stepTypes: {},
        entities: [],
        actions: [],
        triggers: [],
        rules: [],
        decisionTables: [],
        edgeFunctions: [],
        modules: { operations: true },
        generatedAt: '',
      },
    },
    'workflow:templates:installed': { data: new Set<string>() },
  } as Record<string, { data: unknown }>,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => ({
    data: key ? mocks.reads[key]?.data : undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('../lib/marketplace', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/marketplace')>()),
  installTemplate: mocks.installTemplate,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpRole: () => 'tenant_admin',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

import TemplatesPage from './TemplatesPage';

afterEach(() => {
  cleanup();
  mocks.invalidate.mockClear();
});

describe('TemplatesPage install invalidation', () => {
  it('invalidates INSTALLED_KEY alongside TEMPLATES_KEY after installing a platform template', async () => {
    render(
      <MemoryRouter>
        <TemplatesPage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: /^Install Daily Digest/ }));
    await waitFor(() => expect(mocks.installTemplate).toHaveBeenCalledTimes(1));
    expect(mocks.invalidate).toHaveBeenCalledWith('workflow:templates');
    expect(mocks.invalidate).toHaveBeenCalledWith('workflow:templates:installed');
  });
});

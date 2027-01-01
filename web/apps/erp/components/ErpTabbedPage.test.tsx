/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ModuleScreenScope } from '@linearbits/sdk/ui';
import { BookOpenIcon } from 'lucide-react';
import { ErpPage } from './ErpPage';
import { ErpTabbedPage } from './ErpTabbedPage';

const mocks = vi.hoisted(() => ({ perms: new Set(['a:view', 'b:view']) }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (perm?: string) => !perm || mocks.perms.has(perm),
  useErpBootstrap: () => ({ data: undefined }),
  useErpSession: () => ({ status: 'idle' }),
}));

afterEach(() => {
  cleanup();
  mocks.perms = new Set(['a:view', 'b:view']);
});

describe('ErpPage Docs button', () => {
  it('renders a Docs link for the active module screen', () => {
    render(
      <MemoryRouter>
        <ModuleScreenScope
          screen={{
            moduleId: 'finance',
            moduleTitle: 'Finance',
            category: 'Finance',
            icon: BookOpenIcon,
            hue: 'emerald',
            path: '/erp/finance',
            modulePath: '/erp/finance',
          }}
        >
          <ErpPage title="Finance overview">
            <div>Body</div>
          </ErpPage>
        </ModuleScreenScope>
      </MemoryRouter>,
    );
    const docs = screen.getByRole('link', { name: 'Finance documentation' });
    expect(docs.getAttribute('href')).toBe('/erp/docs/read/linear-erp/backend/modules/finance');
  });

  it('hides the Docs link when viewing the docs module', () => {
    render(
      <MemoryRouter>
        <ModuleScreenScope
          screen={{
            moduleId: 'docs',
            moduleTitle: 'Docs library',
            category: 'Workspace',
            icon: BookOpenIcon,
            hue: 'slate',
            path: '/erp/docs',
            modulePath: '/erp/docs',
          }}
        >
          <ErpPage title="Docs library">
            <div>Body</div>
          </ErpPage>
        </ModuleScreenScope>
      </MemoryRouter>,
    );
    expect(screen.queryByRole('link', { name: /documentation/i })).toBeNull();
  });
});

describe('ErpTabbedPage', () => {
  it('switches tabs, respects permissions, and suppresses nested h1 headings', () => {
    render(
      <MemoryRouter initialEntries={['/erp/access/webhooks']}>
        <ErpTabbedPage
          title="Webhooks"
          eyebrow="Access"
          tabs={[
            {
              id: 'endpoints',
              label: 'Endpoints',
              permission: 'a:view',
              render: () => (
                <ErpPage title="Child A" actions={<button type="button">New endpoint</button>}>
                  <p>Endpoints body</p>
                </ErpPage>
              ),
            },
            {
              id: 'logs',
              label: 'Logs',
              permission: 'b:view',
              render: () => (
                <ErpPage title="Child B">
                  <p>Logs body</p>
                </ErpPage>
              ),
            },
          ]}
        />
      </MemoryRouter>,
    );

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(screen.getByRole('heading', { level: 1, name: 'Webhooks' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'New endpoint' })).toBeTruthy();
    expect(screen.getByText('Endpoints body')).toBeTruthy();

    fireEvent.click(screen.getByRole('tab', { name: 'Logs' }));
    expect(screen.getByText('Logs body')).toBeTruthy();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
  });

  it('hides tabs the viewer lacks permission for and falls back cleanly', () => {
    mocks.perms = new Set(['b:view']);
    render(
      <MemoryRouter initialEntries={['/erp/access/webhooks?tab=endpoints']}>
        <ErpTabbedPage
          title="Webhooks"
          tabs={[
            { id: 'endpoints', label: 'Endpoints', permission: 'a:view', render: () => <p>A</p> },
            { id: 'logs', label: 'Logs', permission: 'b:view', render: () => <p>B</p> },
          ]}
        />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('tab')).toBeNull();
    expect(screen.getByText('B')).toBeTruthy();
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, afterEach, it, expect, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { listEntities } from '@erp-platform/api/client';
import { RecordActionReview } from './RecordActionReview';
import { EntityTablePage } from './EntityTablePage';
import type { PlatformModule } from '@linearbits/sdk';

const modules = Object.values(
  import.meta.glob<PlatformModule>('../../../modules/*/*/module.ts', {
    eager: true,
    import: 'default',
  }),
);

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(
    async (_entity: string, { page = 1, size = 25 }: { page?: number; size?: number } = {}) => ({
      items: [{ id: 'row-' + page, name: 'Fixture' }],
      total: 100,
      page,
      size,
      hasMore: page * size < 100,
    }),
  ),
  erpRequest: vi.fn(),
  fetchEntitiesById: vi.fn(async () => []),
  getEntityLifecycle: vi.fn(async () => ({ can_delete: false, archivable: false })),
}));

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetErpResourcesForTests();
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const features = modules.flatMap((module) =>
  (module.entities ?? []).map((surface) => ({
    path: '/erp/' + module.id + '/' + surface.id,
    surface,
    module,
  })),
);
it.each(features)(
  '$path pages by keyboard, shares a typed query and restores a saved view over pending edits',
  async ({ path, surface, module }) => {
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(
      <MemoryRouter initialEntries={[path + '?view=table']}>
        <EntityTablePage surface={surface} moduleTitle={module.title} icon={module.icon} />
      </MemoryRouter>,
    );
    const search = await screen.findByRole<HTMLInputElement>('searchbox');
    const expectPage = async (page: number) =>
      waitFor(() =>
        expect(listEntities).toHaveBeenCalledWith(
          surface.entity,
          expect.objectContaining({ page }),
        ),
      );
    await expectPage(1);
    fireEvent.keyDown(document.body, { key: '.' });
    await expectPage(2);
    fireEvent.keyDown(document.body, { key: ',' });
    fireEvent.click(screen.getByTitle('Saved views'));
    fireEvent.change(screen.getByPlaceholderText('Name this view'), {
      target: { value: 'Baseline list' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    fireEvent.change(search, { target: { value: 'Requested & visible' } });
    fireEvent.click(screen.getByRole('button', { name: 'Copy list link' }));
    await waitFor(() => expect(copy).toHaveBeenCalled());
    const link = new URL(copy.mock.calls.at(-1)![0]);
    expect(link.pathname).toBe(path);
    expect(link.searchParams.get('q')).toBe('Requested & visible');
    expect(link.searchParams.has('page')).toBe(false);
    fireEvent.click(screen.getByTitle('Saved views'));
    fireEvent.click(screen.getByRole('button', { name: 'Baseline list' }));
    expect(search.value).toBe('');
  },
);

const actions = features.flatMap(({ path, surface }) =>
  (surface.actions ?? []).map((action) => ({
    path,
    action,
    title: surface.noun,
  })),
);
it.each(actions)(
  '$path/$action.id finds, previews and copies the eligible configured action',
  async ({ action, title }) => {
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    const preview = vi.fn();
    const record = title + ' 123';
    render(
      <RecordActionReview title={record} actions={[action]} onPreview={preview} busy={false} />,
    );
    fireEvent.click(screen.getByText(/Review available actions/));
    const search = screen.getByLabelText('Find a record action');
    fireEvent.change(search, { target: { value: 'unmatched-fixture-phrase' } });
    expect(screen.getByText('No matching actions')).toBeTruthy();
    fireEvent.change(search, { target: { value: action.label } });
    fireEvent.click(screen.getByRole('button', { name: 'Preview ' + action.label }));
    expect(preview).toHaveBeenCalledWith(action);
    fireEvent.click(screen.getByLabelText('Copy ' + action.label + ' summary'));
    await waitFor(() =>
      expect(copy).toHaveBeenCalledWith(
        [record, action.label, action.confirm, action.input?.label, action.reason?.label]
          .filter(Boolean)
          .join('\n'),
      ),
    );
  },
);

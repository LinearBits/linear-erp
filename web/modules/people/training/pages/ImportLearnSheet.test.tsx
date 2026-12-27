// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LearnCatalogTrainingCourse } from '../lib/learnCatalogBridge';

const { push, importLearnCourses, reload, resource } = vi.hoisted(() => ({
  push: vi.fn(),
  importLearnCourses: vi.fn<(tenant: string, company: string, ids: string[]) => Promise<unknown>>(),
  reload: vi.fn(),
  resource: { error: null as string | null },
}));

const COURSE: LearnCatalogTrainingCourse = {
  id: 'dsa',
  code: 'LEARN:DSA',
  title: 'Data structures',
  summary: 'Arrays to graphs.',
  family: 'cs',
  topicCount: 2,
  itemCount: 5,
  problemCount: 0,
  estimatedHours: 3,
  learnHref: '/learn/dsa',
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key && !resource.error ? [COURSE] : undefined,
    loading: false,
    error: key ? resource.error : null,
    reload,
    updatedAt: null,
  }),
}));
vi.mock('../lib/learnCatalogBridge', () => ({
  fetchLearnCatalogForTraining: vi.fn(),
  importLearnCourses,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 'tenant-1' } }),
  useErpCompany: () => ({ id: 'company-1' }),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

import { ImportLearnSheet } from './ImportLearnSheet';

afterEach(() => {
  cleanup();
  push.mockReset();
  importLearnCourses.mockReset();
  reload.mockReset();
  resource.error = null;
});

function renderSheet(existingCodes: ReadonlySet<string> = new Set()) {
  const tree = (codes: ReadonlySet<string>) => (
    <ImportLearnSheet open onClose={() => {}} existingCodes={codes} onImported={() => {}} />
  );
  const view = render(tree(existingCodes));
  return { rerender: (codes: ReadonlySet<string>) => view.rerender(tree(codes)) };
}

describe('ImportLearnSheet', () => {
  it('imports a course, then hands focus to its row once it shows as imported', async () => {
    let finish: (value: unknown) => void = () => {};
    importLearnCourses.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    const { rerender } = renderSheet();
    const list = screen.getByRole('list', { name: 'Linear Learn courses' });
    const button = within(list).getByRole('button', { name: 'Import' });
    button.focus();
    fireEvent.click(button);

    expect(importLearnCourses).toHaveBeenCalledWith('tenant-1', 'company-1', ['dsa']);
    expect(within(list).getByRole('button', { name: 'Importing…' }).getAttribute('aria-busy')).toBe(
      'true',
    );
    expect(document.activeElement).toBe(button);

    finish([]);
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith('Imported “Data structures” from Linear Learn', 'success'),
    );
    rerender(new Set(['LEARN:DSA']));
    expect(within(list).getByText('Imported')).toBeTruthy();
    expect(document.activeElement).toBe(within(list).getByRole('link', { name: /Preview/ }));
  });

  it('offers a retry when the Linear Learn catalog cannot load', () => {
    resource.error = 'Could not load Linear Learn catalog (503)';
    renderSheet();
    expect(screen.getByText('Could not load the Linear Learn courses')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });
});

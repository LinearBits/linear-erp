/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ATTRIBUTE_TEMPLATES } from '../lib/attributeTemplates';

const mocks = vi.hoisted(() => ({
  createEntity: vi.fn(),
  codes: [] as string[],
  failing: false,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.failing
      ? undefined
      : {
          items: mocks.codes.map((code, i) => ({
            id: `a${i}`,
            attribute_code: code,
            attribute_name: code,
          })),
          total: mocks.codes.length,
        },
    error: mocks.failing ? 'Offline' : null,
    errorStatus: null,
    loading: false,
    reload: mocks.reload,
    updatedAt: mocks.failing ? null : Date.now(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: mocks.createEntity,
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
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

import AttributeTemplatesPage from './AttributeTemplatesPage';

function renderTemplates() {
  render(
    <MemoryRouter initialEntries={['/erp/catalog/attribute-templates']}>
      <AttributeTemplatesPage />
    </MemoryRouter>,
  );
}

const first = ATTRIBUTE_TEMPLATES[0]!;

afterEach(() => {
  cleanup();
  mocks.codes = [];
  mocks.failing = false;
  mocks.reload.mockClear();
  mocks.createEntity.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('AttributeTemplatesPage', () => {
  it('shows every template and links the ones already added', () => {
    mocks.codes = [first.code];
    renderTemplates();
    const cards = screen.getByRole('list', { name: 'Templates' });
    expect(cards.querySelectorAll(':scope > li')).toHaveLength(ATTRIBUTE_TEMPLATES.length);
    expect(screen.getByText(/· 1 added$/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Added' }).getAttribute('href')).toBe(
      '/erp/catalog/attributes?record=a0',
    );
  });

  it('shows the added templates again when hiding them left nothing', () => {
    mocks.codes = ATTRIBUTE_TEMPLATES.map((t) => t.code);
    renderTemplates();
    fireEvent.click(screen.getByRole('switch', { name: 'Hide added' }));
    expect(screen.getByText('Every template is added')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show added templates' }));
    expect(screen.getByRole('list', { name: 'Templates' })).toBeTruthy();
  });

  it('moves focus to the added template once its Add button turns into a link', async () => {
    mocks.createEntity.mockImplementation(() => {
      mocks.codes = [first.code];
      return Promise.resolve({ id: 'a0' });
    });
    renderTemplates();
    const card = screen.getByRole('list', { name: `${first.name} values` }).closest('li')!;
    const add = within(card).getByRole('button', { name: 'Add' });
    add.focus();
    fireEvent.click(add);
    await waitFor(() =>
      expect(document.activeElement).toBe(within(card).getByRole('link', { name: 'Added' })),
    );
  });

  it('offers a retry when the attributes cannot be checked', () => {
    mocks.failing = true;
    renderTemplates();
    expect(screen.getByRole('alert').textContent).toContain('Could not check your attributes.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});

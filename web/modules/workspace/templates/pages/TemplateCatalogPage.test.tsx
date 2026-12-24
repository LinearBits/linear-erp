// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import TemplateCatalogPage from './TemplateCatalogPage';

const listEntities = vi.fn();
const createEntity = vi.fn();
const request = vi.fn();

vi.mock('@erp/components/ErpPage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/ErpPage')>()),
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
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => listEntities(...args) as Promise<unknown>,
  createEntity: (...args: unknown[]) => createEntity(...args) as Promise<unknown>,
  erpRequest: (...args: unknown[]) => request(...args) as Promise<unknown>,
  getEntity: vi.fn(),
}));

const TEMPLATES = [
  {
    id: 't1',
    name: 'Branded invoice',
    category: 'invoice',
    is_default: true,
    is_active: true,
    updated_at: '2026-11-18T10:00:00Z',
  },
  {
    id: 't2',
    name: 'Plain invoice',
    category: 'invoice',
    is_default: false,
    is_active: true,
    updated_at: '2026-11-02T10:00:00Z',
  },
];

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderAt(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/templates/catalog${search}`]}>
      <TemplateCatalogPage />
      <Where />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  resetErpResourcesForTests();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  listEntities.mockReset();
  createEntity.mockReset();
  request.mockReset();
  listEntities.mockResolvedValue({ items: TEMPLATES, total: TEMPLATES.length });
  createEntity.mockResolvedValue({ id: 't-new' });
  request.mockResolvedValue({ data: [{ name: 'company_header', content: '<h1>Co</h1>' }] });
});
afterEach(cleanup);

describe('TemplateCatalogPage', () => {
  it('shows what each document prints with', async () => {
    renderAt();
    const invoices = (await screen.findByRole('heading', { name: 'Invoice' })).closest('section');
    expect(
      within(invoices as HTMLElement).getByRole('link', { name: 'Branded invoice' }),
    ).toBeTruthy();
    expect(within(invoices as HTMLElement).getByText('2 templates')).toBeTruthy();
    expect(await screen.findByText('{{> company_header}}')).toBeTruthy();
  });

  it('says when the filters hide every template, and clears them', async () => {
    renderAt('?kind=quotation');
    fireEvent.click(await screen.findByRole('button', { name: 'Every template' }));
    expect(await screen.findByText('No templates to show')).toBeTruthy();
    expect(
      screen.getByText('Pick another document type, or show inactive templates.'),
    ).toBeTruthy();
    expect(screen.queryByText('No templates of your own yet')).toBeNull();
    expect(screen.queryByText('Make your first template')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const table = screen.getByRole('table', { name: 'Templates' });
    expect(within(table).getByText('Plain invoice')).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('');
  });

  it('offers a retry when the templates could not load', async () => {
    listEntities.mockRejectedValueOnce(new Error('The server is down.'));
    renderAt();
    expect(await screen.findByText('Could not load the templates')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'Invoice' })).toBeTruthy();
  });

  it('says in both layouts when only the most recent templates are listed', async () => {
    listEntities.mockResolvedValue({ items: TEMPLATES, total: 340 });
    renderAt();
    const note = 'Showing 2 of 340 templates, the ones changed most recently.';
    expect(await screen.findByText(note)).toBeTruthy();
    expect(screen.getByText('340')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Every template' }));
    await screen.findByRole('table', { name: 'Templates' });
    expect(screen.getByText(note)).toBeTruthy();
  });

  it('installs predefined starter layouts in one click and marks them default when none exists', async () => {
    renderAt('?kind=quotation');
    await screen.findByText('Commercial Quotation with Acceptance');
    fireEvent.click(screen.getByRole('button', { name: 'Add template' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith(
        'Template',
        expect.objectContaining({
          name: 'Commercial Quotation with Acceptance',
          category: 'quotation',
          is_default: true,
          is_active: true,
        }),
      ),
    );
  });
});

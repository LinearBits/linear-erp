// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const exportCall = vi.fn((..._args: unknown[]) =>
  Promise.resolve({ filename: 'customers.json', mimeType: 'application/json', content: '[]' }),
);
const saved = vi.fn();
const toast = vi.fn();

vi.mock('@erp-platform/api/platformApi', () => ({
  exportErpEntities: (...args: unknown[]) => exportCall(...args),
}));
vi.mock('../lib/download', () => ({
  downloadText: (...args: unknown[]) => saved(...args),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpBootstrap: () => ({ data: undefined }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import type { PlatformModule } from '@linearbits/sdk';
import { ErpRegistryContext } from '@erp/components/registryContext';
import ExportCenterPage from './ExportCenterPage';

const modules = [
  {
    id: 'catalog',
    entities: [
      {
        entity: 'Product',
        fields: [
          { key: 'name', label: 'Name', type: 'text' },
          { key: 'sku', label: 'Product code', type: 'text' },
        ],
      },
      { entity: 'Customer', fields: [{ key: 'name', label: 'Name', type: 'text' }] },
    ],
  },
] as unknown as readonly PlatformModule[];

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.search}</output>;
}

afterEach(() => {
  cleanup();
  exportCall.mockClear();
  saved.mockClear();
  toast.mockClear();
});

function renderExport(path = '/erp/operations/export') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <ErpRegistryContext.Provider value={{ modules, enabledModules: undefined, can: () => true }}>
        <ExportCenterPage />
      </ErpRegistryContext.Provider>
      <Where />
    </MemoryRouter>,
  );
}

const download = () => screen.getByRole('button', { name: 'Download export' });

describe('ExportCenterPage', () => {
  it('opens on the list and format the link names, and exports them', async () => {
    renderExport('/erp/operations/export?entity=Customer&format=json');
    expect(
      (screen.getByRole('combobox', { name: 'What to export' }) as HTMLSelectElement).value,
    ).toBe('Customer');
    expect((screen.getByRole('combobox', { name: 'Format' }) as HTMLSelectElement).value).toBe(
      'json',
    );
    await act(async () => {
      fireEvent.click(download());
      await Promise.resolve();
    });
    expect(exportCall).toHaveBeenCalledWith({ entity_name: 'Customer', format: 'json' });
    expect(saved).toHaveBeenCalledWith('customers.json', '[]', 'application/json');
  });

  it('does not save a CSV the server cut short, and says it failed', async () => {
    exportCall.mockResolvedValueOnce({
      filename: 'product-export.csv',
      mimeType: 'text/csv;charset=utf-8',
      content: 'id,name\np1,Mug\n\n# EXPORT INCOMPLETE: the export failed before the last row\n',
    });
    renderExport();
    await act(async () => {
      fireEvent.click(download());
      await Promise.resolve();
    });
    expect(saved).not.toHaveBeenCalled();
    expect(toast).toHaveBeenCalledWith(
      expect.stringMatching(/stopped before the last row/),
      'error',
    );
  });

  it('keeps the picked list in the address', () => {
    renderExport();
    fireEvent.change(screen.getByRole('combobox', { name: 'What to export' }), {
      target: { value: 'Invoice' },
    });
    expect(screen.getByTestId('where').textContent).toBe('?entity=Invoice');
  });

  it('exports the columns ticked by their names, for the picked list only', async () => {
    renderExport();
    fireEvent.click(screen.getByLabelText('Product code'));
    fireEvent.click(screen.getByLabelText('Name'));
    await act(async () => {
      fireEvent.click(download());
      await Promise.resolve();
    });
    expect(exportCall).toHaveBeenLastCalledWith({
      entity_name: 'Product',
      format: 'csv',
      columns: ['sku', 'name'],
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'What to export' }), {
      target: { value: 'Customer' },
    });
    await act(async () => {
      fireEvent.click(download());
      await Promise.resolve();
    });
    expect(exportCall).toHaveBeenLastCalledWith({ entity_name: 'Customer', format: 'csv' });
  });

  it('keeps selected columns across searches and exports them in the new order', async () => {
    renderExport();
    fireEvent.click(screen.getByLabelText('Name'));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find columns' }), {
      target: { value: 'sku' },
    });
    expect(screen.queryByLabelText('Name')).toBeNull();
    fireEvent.click(screen.getByLabelText('Product code'));
    fireEvent.click(screen.getByRole('button', { name: 'Move Product code up' }));
    await act(async () => fireEvent.click(download()));
    expect(exportCall).toHaveBeenLastCalledWith({
      entity_name: 'Product',
      format: 'csv',
      columns: ['sku', 'name'],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear columns' }));
    expect(screen.queryByRole('button', { name: 'Move Product code up' })).toBeNull();
  });

  it('carries builder filters into JSON and resets them when the entity changes', async () => {
    renderExport();
    fireEvent.click(screen.getByRole('button', { name: 'Add filter', hidden: true }));
    fireEvent.change(screen.getByLabelText('Filter value 1'), { target: { value: 'Mug' } });
    fireEvent.click(screen.getByRole('button', { name: 'Write filter as JSON', hidden: true }));
    const json = screen.getByRole('textbox', {
      name: 'Filter JSON',
      hidden: true,
    }) as HTMLTextAreaElement;
    expect(JSON.parse(json.value)).toEqual({ name: 'Mug' });
    fireEvent.change(screen.getByRole('combobox', { name: 'What to export' }), {
      target: { value: 'Customer' },
    });
    await act(async () => fireEvent.click(download()));
    expect(exportCall).toHaveBeenLastCalledWith({ entity_name: 'Customer', format: 'csv' });
  });

  it('offers no columns for a JSON file, which always carries them all', () => {
    renderExport('/erp/operations/export?format=json');
    expect(screen.queryByRole('group', { name: 'Columns' })).toBeNull();
    expect(screen.getByText(/every column/i)).toBeTruthy();
  });

  it('builds filters with fields and conditions without typing JSON, and keeps JSON fallback', async () => {
    renderExport();
    fireEvent.click(screen.getByRole('button', { name: 'Add filter', hidden: true }));
    fireEvent.change(screen.getByLabelText('Filter value 1'), { target: { value: 'Mug' } });
    await act(async () => {
      fireEvent.click(download());
      await Promise.resolve();
    });
    expect(exportCall).toHaveBeenLastCalledWith({
      entity_name: 'Product',
      format: 'csv',
      filters: { name: 'Mug' },
    });

    fireEvent.click(screen.getByRole('button', { name: 'Write filter as JSON', hidden: true }));
    const filter = screen.getByRole('textbox', { name: 'Filter JSON', hidden: true });
    fireEvent.change(filter, { target: { value: '{status' } });
    fireEvent.click(download());
    expect(screen.getByRole('alert').textContent).toMatch(/filter is not written correctly/);
    expect(filter.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(filter);
  });
});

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
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import ExportCenterPage from './ExportCenterPage';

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
      <ExportCenterPage />
      <Where />
    </MemoryRouter>,
  );
}

const download = () => screen.getByRole('button', { name: 'Download export' });

describe('ExportCenterPage', () => {
  it('opens on the list and format the link names, and exports them', async () => {
    renderExport('/erp/operations/export?entity=Customer&format=json');
    expect((screen.getByRole('combobox', { name: 'Entity' }) as HTMLSelectElement).value).toBe(
      'Customer',
    );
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
    fireEvent.change(screen.getByRole('combobox', { name: 'Entity' }), {
      target: { value: 'Invoice' },
    });
    expect(screen.getByTestId('where').textContent).toBe('?entity=Invoice');
  });

  it('focuses a filter that is not JSON instead of sending it', () => {
    renderExport();
    const filter = screen.getByRole('textbox', { name: 'Filter JSON (optional)' });
    fireEvent.change(filter, { target: { value: '{status' } });
    fireEvent.click(download());
    expect(exportCall).not.toHaveBeenCalled();
    expect(screen.getByRole('alert').textContent).toBe('The filter is not valid JSON.');
    expect(filter.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(filter);
  });
});

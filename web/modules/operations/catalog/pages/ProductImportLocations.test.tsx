// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useRoleView', () => ({ useCustomFields: () => [] }));

import ProductImportPage from './ProductImportPage';

const show = () =>
  render(
    <MemoryRouter>
      <ProductImportPage />
    </MemoryRouter>,
  );

beforeEach(() => resetErpResourcesForTests());
afterEach(cleanup);

describe('ProductImportPage locations and row outcomes', () => {
  it('says the locations did not load, and loads them again', async () => {
    vi.mocked(listEntities).mockRejectedValueOnce(new Error('Server down'));
    show();
    expect(await screen.findByText(/Could not load the locations/)).toBeTruthy();
    vi.mocked(listEntities).mockResolvedValue({ items: [{ id: 'w1', name: 'Mall' }] } as never);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('option', { name: 'Mall' })).toBeTruthy();
  });

  it('names what happens to each row in words', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [] } as never);
    vi.mocked(callErpFunction).mockResolvedValue({
      dry_run: true,
      total: 2,
      created: 1,
      updated: 0,
      skipped: 1,
      failed: 0,
      rows: [
        { row: 1, name: 'Mug', sku: 'M1', action: 'create' },
        { row: 2, name: 'Cup', sku: 'C1', action: 'skip' },
      ],
    });
    show();
    fireEvent.change(screen.getByLabelText('Or paste CSV rows directly'), {
      target: { value: 'name,sku\nMug,M1\nCup,C1' },
    });
    fireEvent.click(await screen.findByRole('button', { name: /preview/i }));
    await waitFor(() => expect(screen.getByText('New')).toBeTruthy());
    expect(screen.getByText('Skipped')).toBeTruthy();
    expect(screen.queryByText('create')).toBeNull();
  });
});

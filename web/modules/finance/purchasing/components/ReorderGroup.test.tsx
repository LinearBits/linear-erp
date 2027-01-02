/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ReorderGroup } from './ReorderGroup';
import type { Suggestion } from '../lib/reorder';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/client', async (orig) => ({
  ...(await orig<typeof import('@erp-platform/api/client')>()),
  listEntities: api.listEntities,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCompany: () => ({ currency: 'USD' }),
  useErpCurrency: () => 'USD',
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetErpResourcesForTests();
});

const item: Suggestion = {
  key: '|p-un|',
  productId: 'p-un',
  variantId: '',
  warehouseId: '',
  name: 'Mug',
  variantName: '',
  sku: 'MUG-1',
  onHand: 2,
  threshold: 10,
  onOrder: 0,
  quantity: 8,
  unitCost: 5,
  listed: false,
  pack: null,
  supplierId: '',
};

describe('ReorderGroup', () => {
  it('filters unassigned supplier picker to active vendors', async () => {
    api.listEntities.mockResolvedValue({ items: [], total: 0, page: 1, size: 50, hasMore: false });
    render(
      <MemoryRouter>
        <ReorderGroup
          group={{ key: '|', supplierId: '', warehouseId: '', suggestions: [item] }}
          rows={[item]}
          vendor={undefined}
          warehouseName=""
          currency="USD"
          edits={{ unpicked: new Set(), quantities: {}, costs: {} }}
          chosen=""
          drafted={undefined}
          error={null}
          busy={false}
          blocked={false}
          frozen={false}
          onChoose={() => {}}
          onPick={() => {}}
          onSelect={() => {}}
          onQuantity={() => {}}
          onCost={() => {}}
          onDraft={() => {}}
          canOpenProduct={false}
        />
      </MemoryRouter>,
    );
    fireEvent.focus(screen.getByRole('combobox', { name: 'Supplier' }));
    await waitFor(() =>
      expect(api.listEntities).toHaveBeenCalledWith(
        'Vendor',
        expect.objectContaining({ filter: { status: 'active' } }),
      ),
    );
  });
});

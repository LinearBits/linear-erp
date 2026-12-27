/** @vitest-environment happy-dom */
import { useEffect, useState, type ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { AddFoundItemSheet } from './AddFoundItemSheet';

const VARIANTS = Array.from({ length: 230 }, (_, i) => ({
  id: `v${i + 1}`,
  name: `Size ${String(i + 1).padStart(3, '0')}`,
}));

vi.mock('@erp-platform/api/client', () => ({
  listEntities: (_: string, { page = 1, size }: { page?: number; size: number }) =>
    Promise.resolve({
      items: VARIANTS.slice((page - 1) * size, page * size),
      total: VARIANTS.length,
    }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    const [data, setData] = useState<unknown>(null);
    useEffect(() => {
      if (key) void load(new AbortController().signal).then(setData);
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [key]);
    return { data, error: null, loading: false, reload: vi.fn() };
  },
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ onChange }: { readonly onChange: (id: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onChange('p1')}>
      Pick the item
    </button>
  ),
}));
vi.mock('@erp/components/Sheet', () => ({
  Sheet: ({ children }: { readonly children: ReactNode }) => <section>{children}</section>,
  SheetCancel: () => null,
}));

afterEach(cleanup);

it('offers every variant of a product with more than one page of them', async () => {
  render(<AddFoundItemSheet onAdd={vi.fn()} onClose={vi.fn()} />);
  fireEvent.click(screen.getByText('Pick the item'));
  const select = await screen.findByRole('combobox');
  expect(await within(select).findByRole('option', { name: /Size 230/ })).toBeTruthy();
});

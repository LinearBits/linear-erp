/** @vitest-environment happy-dom */
import { useEffect, useState } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { ComposerVariantSelect } from './ComposerVariantSelect';

const VARIANTS = Array.from({ length: 230 }, (_, i) => ({
  id: `v${i + 1}`,
  name: `Size ${i + 1}`,
}));

vi.mock('@erp-platform/api/client', () => ({
  listEntities: (_: string, { page = 1, size }: { page?: number; size: number }) =>
    Promise.resolve({
      items: VARIANTS.slice((page - 1) * size, page * size),
      total: VARIANTS.length,
    }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string, load: (signal: AbortSignal) => Promise<unknown>) => {
    const [data, setData] = useState<unknown>(null);
    useEffect(() => {
      void load(new AbortController().signal).then(setData);
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [key]);
    return { data, error: null, loading: false, reload: vi.fn() };
  },
}));

afterEach(cleanup);

it('offers every variant of a product with more than one page of them', async () => {
  render(<ComposerVariantSelect productId="p1" value="" onChange={vi.fn()} />);
  expect(await screen.findByRole('option', { name: 'Size 230' })).toBeTruthy();
});

import { expect, it, vi } from 'vitest';
import type { ProductImportItemPayload } from './productImport';
import { runProductImport } from './productImportRun';

it('numbers rows as the file does and refuses a SKU an earlier batch had', async () => {
  const items: ProductImportItemPayload[] = Array.from({ length: 203 }, (_, i) => ({
    name: `Item ${i + 1}`,
    sku: i === 200 ? 's5' : `S${i + 1}`,
  }));
  const send = vi.fn((batch: readonly ProductImportItemPayload[]) =>
    Promise.resolve({
      dry_run: true,
      total: batch.length,
      created: batch.length,
      updated: 0,
      skipped: 0,
      failed: 0,
      categories_created: ['Drinks'],
      rows: batch.map((item, i) => ({
        row: i + 1,
        sku: item.sku ?? '',
        action: 'create' as const,
      })),
    }),
  );
  const { result, error } = await runProductImport(items, send, vi.fn());
  expect(error).toBeNull();
  expect(send.mock.calls.map(([batch]) => batch.length)).toEqual([100, 100, 2]);
  expect(result).toMatchObject({ total: 203, created: 202, failed: 1, dry_run: true });
  expect(result.categories_created).toEqual(['Drinks']);
  expect(result.rows[200]).toMatchObject({ row: 201, action: 'error' });
  expect(result.rows[200]?.error).toContain('row 5');
  expect(result.rows[202]).toMatchObject({ row: 203, sku: 'S203' });
});

it('flags a duplicate product name more than 100 rows later during dry-run preview', async () => {
  const items: ProductImportItemPayload[] = Array.from({ length: 150 }, (_, i) => ({
    name: i === 120 ? '  item 12  ' : `Item ${i + 1}`,
    sku: `SKU-${i + 1}`,
  }));
  const send = vi.fn((batch: readonly ProductImportItemPayload[]) =>
    Promise.resolve({
      dry_run: true,
      total: batch.length,
      created: batch.length,
      updated: 0,
      skipped: 0,
      failed: 0,
      categories_created: [],
      rows: batch.map((item, i) => ({
        row: i + 1,
        sku: item.sku ?? '',
        action: 'create' as const,
      })),
    }),
  );
  const { result, error } = await runProductImport(items, send, vi.fn(), { dryRun: true });
  expect(error).toBeNull();
  expect(result).toMatchObject({ total: 150, created: 149, failed: 1, dry_run: true });
  expect(result.rows[120]).toMatchObject({ row: 121, action: 'error' });
  expect(result.rows[120]?.error).toContain('row 12');
});

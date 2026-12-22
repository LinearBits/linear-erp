// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { connectPosTerminalSession, resetErpSessionForTests } from '@erp-platform/api/session';
import { memoryIndexedDb } from '../lib/memoryIndexedDb.testkit';
import { downloadPosCatalog } from '../lib/posCatalogReads';
import { clearPosSnapshot, readPosSnapshot } from '../lib/posSnapshot';
import { useScanToSale } from './useScanToSale';

const mocks = vi.hoisted(() => ({
  scan: null as null | ((code: string) => void),
  toast: vi.fn(),
  list: vi.fn(),
}));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => ({ push: mocks.toast }) }));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: mocks.list,
}));
vi.mock('../lib/posApi', () => ({
  lookupCode: vi.fn(() => Promise.reject(new ErpApiError('no server', 0))),
}));
vi.mock('./ProductSearch', () => ({ variantsOf: vi.fn() }));
vi.mock('../lib/useTillDevice', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/useTillDevice')>()),
  useWedgeScanner: (cb: (code: string) => void) => {
    mocks.scan = cb;
  },
}));

const SHARED = { tenantId: 't-1', companyId: 'c-1', registerId: 'shared' };
const shop: Record<string, Record<string, unknown>[]> = {
  Product: [
    { id: 'tea', name: 'Tea', barcodes: ['111', '222'] },
    { id: 'shirt', name: 'Shirt', barcode: '333' },
    { id: 'dates', name: 'Dates', scale_number: '12345', unit_of_measure: 'kg' },
  ],
  ProductVariant: [{ id: 'shirt-l', product_id: 'shirt', name: 'Large', barcode: '444' }],
  Category: [],
};

beforeEach(async () => {
  vi.clearAllMocks();
  const idb = memoryIndexedDb();
  vi.stubGlobal('indexedDB', idb.indexedDB);
  vi.stubGlobal('IDBKeyRange', idb.IDBKeyRange);
  resetErpSessionForTests();
  connectPosTerminalSession({ tenantId: 't-1', companyId: 'c-1' }, 'token', 'u-1');
  await clearPosSnapshot(SHARED);
  mocks.list.mockImplementation(async (entity: string) => ({
    items: shop[entity] ?? [],
    total: shop[entity]?.length ?? 0,
  }));
  expect(await downloadPosCatalog(new AbortController().signal)).toBe(true);
});
afterEach(cleanup);

async function scanned(code: string) {
  const onItem = vi.fn();
  renderHook(() => useScanToSale({ enabled: true, onScanned: () => {}, onItem }));
  await act(async () => mocks.scan?.(code));
  await waitFor(() =>
    expect(onItem.mock.calls.length + mocks.toast.mock.calls.length).toBeGreaterThan(0),
  );
  return onItem.mock.calls[0]?.[0] as
    | { product: { id: string }; variant?: { id: string } | null; quantity?: number }
    | undefined;
}

it('finds a second barcode and a variant nobody had opened before the outage', async () => {
  expect((await scanned('222'))?.product.id).toBe('tea');
  cleanup();
  expect((await scanned('444'))?.variant?.id).toBe('shirt-l');
});

it('takes the weight from a scale label', async () => {
  const item = await scanned('2012345012504');
  expect(item?.product.id).toBe('dates');
  expect(item?.quantity).toBeCloseTo(1.25);
});

it('asks for the variant instead of selling the plain product', async () => {
  expect(await scanned('333')).toBeUndefined();
  expect(mocks.toast).toHaveBeenCalledWith(expect.stringMatching(/has variants/), 'warn');
});

it('keeps the last whole catalog when a new reading fails part-way', async () => {
  vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 60 * 60_000);
  mocks.list.mockImplementation(async (entity: string) => {
    if (entity === 'Product') return { items: [{ id: 'only', name: 'Only' }], total: 1 };
    throw new ErpApiError('no server', 0);
  });
  await expect(downloadPosCatalog(new AbortController().signal)).rejects.toThrow('no server');
  vi.restoreAllMocks();
  expect((await readPosSnapshot(SHARED))?.catalog?.products).toHaveLength(3);
});

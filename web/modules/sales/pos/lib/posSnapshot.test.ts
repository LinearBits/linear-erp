import { beforeEach, describe, expect, it } from 'vitest';
import {
  clearPosSnapshot,
  lookupSnapshotBarcode,
  mergePosSnapshotCatalog,
  nextOfflineReceiptNumber,
  readPosSnapshot,
  replacePosSnapshotCatalog,
  resetPosSnapshotFallbackForTests,
  savePosSnapshotMeta,
  searchSnapshotProducts,
} from './posSnapshot';

const SCOPE = { tenantId: 't-1', companyId: 'c-1', registerId: 'reg-ab12-34' };
const OTHER_SCOPE = { tenantId: 't-2', companyId: 'c-2', registerId: 'reg-ab12-34' };

describe('posSnapshot', () => {
  beforeEach(() => {
    resetPosSnapshotFallbackForTests();
    globalThis.localStorage?.clear();
  });

  it('stores and isolates metadata and catalog by tenant, company, and register', async () => {
    await savePosSnapshotMeta(SCOPE, {
      deviceId: 'd-1',
      registerId: SCOPE.registerId,
      registerName: 'Front Counter',
      warehouseId: 'w-1',
      tenantId: SCOPE.tenantId,
      companyId: SCOPE.companyId,
      currency: 'EGP',
      syncedAt: '2026-12-21T12:00:00Z',
    });
    await mergePosSnapshotCatalog(SCOPE, {
      products: [
        {
          id: 'p-1',
          name: 'Arabic Coffee 250g',
          sku: 'COF-250',
          barcode: '6221000000012',
          price: 120,
          category_id: 'cat-1',
          available_in_pos: true,
        },
        {
          id: 'p-hidden',
          name: 'Backoffice Supply',
          sku: 'SUP-1',
          available_in_pos: false,
        },
      ],
      variants: [
        {
          id: 'v-1',
          product_id: 'p-1',
          name: 'Dark Roast',
          sku: 'COF-250-DR',
          barcode: '6221000000099',
          price: 135,
        },
      ],
      categories: [{ id: 'cat-1', name: 'Coffee' }],
    });

    const loaded = await readPosSnapshot(SCOPE);
    expect(loaded?.meta?.registerName).toBe('Front Counter');
    expect(await readPosSnapshot(OTHER_SCOPE)).toBeNull();

    expect(searchSnapshotProducts(loaded?.catalog, 'coffee')).toHaveLength(1);
    expect(searchSnapshotProducts(loaded?.catalog, '', 'cat-1')).toHaveLength(1);
    expect(searchSnapshotProducts(loaded?.catalog, 'supply')).toHaveLength(0);

    expect(lookupSnapshotBarcode(loaded?.catalog, '6221000000012')?.variant).toBeNull();
    expect(lookupSnapshotBarcode(loaded?.catalog, '6221000000099')?.variant?.['id']).toBe('v-1');
    expect(lookupSnapshotBarcode(loaded?.catalog, 'cof-250-dr')?.product['id']).toBe('p-1');

    await clearPosSnapshot(SCOPE);
    expect(await readPosSnapshot(SCOPE)).toBeNull();
  });

  it('produces monotonic provisional offline receipt numbers', () => {
    const first = nextOfflineReceiptNumber('reg-9f8e', 'sale-abc-1234');
    const second = nextOfflineReceiptNumber('reg-9f8e', 'sale-abc-5678');
    expect(first).toBe('OFF-REG9-0001-1234');
    expect(second).toBe('OFF-REG9-0002-5678');
  });

  it('keeps every page when several are saved at once', async () => {
    await Promise.all(
      Array.from({ length: 20 }, (_, i) =>
        mergePosSnapshotCatalog(SCOPE, { products: [{ id: `p-${i}`, name: `P${i}` }] }),
      ),
    );
    expect((await readPosSnapshot(SCOPE))?.catalog?.products).toHaveLength(20);
  });

  it('drops what the shop stopped selling when the whole catalog is read again', async () => {
    await mergePosSnapshotCatalog(SCOPE, { products: [{ id: 'gone', name: 'Gone' }] });
    await replacePosSnapshotCatalog(SCOPE, {
      products: [{ id: 'p-1', name: 'Tea' }],
      variants: [],
      categories: [],
    });
    const catalog = (await readPosSnapshot(SCOPE))?.catalog;
    expect(catalog?.products.map((p) => p.id)).toEqual(['p-1']);
    expect(catalog?.completeAt).toBeTruthy();
  });

  it('finds a product by any of its codes, a barcode before a SKU', async () => {
    await replacePosSnapshotCatalog(SCOPE, {
      products: [
        { id: 'sku-twin', name: 'Twin', sku: '622100' },
        { id: 'p-1', name: 'Tea', barcodes: ['622100', '622200'], ean: '622300' },
        { id: 'p-2', name: 'Rice' },
      ],
      variants: [
        { id: 'v-1', product_id: 'p-2', barcodes: ['777'], scale_number: 42 },
        { id: 'v-orphan', product_id: 'nope', barcode: '622300' },
      ],
      categories: [],
    });
    const catalog = (await readPosSnapshot(SCOPE))?.catalog;
    const found = (code: string) => {
      const hit = lookupSnapshotBarcode(catalog, code);
      return hit && [hit.product.id, hit.variant?.id];
    };
    expect(found('622100')).toEqual(['p-1', undefined]);
    expect(found('622300')).toEqual(['p-1', undefined]);
    expect(found('777')).toEqual(['p-2', 'v-1']);
    expect(found('42')).toEqual(['p-2', 'v-1']);
    expect(found('999')).toBeNull();
    expect(searchSnapshotProducts(catalog, '6222').map((p) => p.id)).toEqual(['p-1']);
  });

  it('finds a pack by its barcode while the server is out of reach', () => {
    const catalog = {
      products: [
        {
          id: 'p-1',
          name: 'Cola',
          barcode: '622100',
          packaging: {
            additional_packages: [
              { package_name: 'Case', units_per_package: 12, package_barcode: '622199' },
            ],
          },
        },
      ],
      variants: [],
    } as unknown as NonNullable<Parameters<typeof lookupSnapshotBarcode>[0]>;
    expect(lookupSnapshotBarcode(catalog, '622199')?.pack).toMatchObject({
      name: 'Case',
      units: 12,
    });
    expect(lookupSnapshotBarcode(catalog, '622100')?.pack).toBeUndefined();
  });
});

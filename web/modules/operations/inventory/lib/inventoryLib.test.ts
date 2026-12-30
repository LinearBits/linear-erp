import { describe, expect, it } from 'vitest';
import {
  cogsByCategory,
  cogsWindow,
  filterCogs,
  normalizeCogs,
  previousCogsPeriod,
  summarizeCogs,
} from './cogs';
import {
  buildLandedCostPayload,
  currencyDecimals,
  draftTotal,
  readLandedCostDetail,
} from './landedCost';
import { buildMatrixRows, columnTotals, filterRows } from './matrix';
import {
  buildQuickReceivePayload,
  buildReceiveOrderPayload,
  companyReceiptDay,
  EMPTY_ENTRY,
  openLines,
  receivingValue,
  splitSerials,
  type OpenLine,
} from './receive';
import { countByStatus, filterValuation, normalizeValuation, valueByWarehouse } from './valuation';

describe('stock matrix', () => {
  const products = [
    { id: 'p1', name: 'Widget', sku: 'W-1', reorder_level: 10 },
    { id: 'p2', name: 'Gadget', sku: 'G-2', reorder_level: 0 },
  ];
  const levels = [
    { product_id: 'p1', warehouse_id: 'a', quantity_on_hand: 4 },
    { product_id: 'p1', warehouse_id: 'b', quantity_on_hand: 3 },
    { product_id: 'p2', warehouse_id: 'a', quantity_on_hand: 0 },
  ];

  it('builds rows with cells, totals and health', () => {
    const rows = buildMatrixRows(products, levels);
    expect(rows[0]).toMatchObject({ id: 'p1', total: 7, health: 'low' });
    expect(rows[0]?.cells.get('b')).toBe(3);
    expect(rows[1]).toMatchObject({ id: 'p2', total: 0, health: 'out' });
    expect(columnTotals(rows, ['a', 'b', 'c'])).toEqual(
      new Map([
        ['a', 4],
        ['b', 3],
        ['c', 0],
      ]),
    );
    expect(filterRows(rows, 'g-2').map((r) => r.id)).toEqual(['p2']);
  });
});

describe('valuation', () => {
  const report = normalizeValuation({
    rows: [
      {
        product_id: 'p1',
        product_name: 'A',
        warehouse_id: 'w1',
        warehouse_name: 'Main',
        quantity: 2,
        unit_cost: 5,
        total_value: 10,
      },
      {
        product_id: 'p2',
        product_name: '',
        warehouse_id: 'w1',
        quantity: 3,
        unit_cost: 0,
        total_value: 0,
      },
      {
        product_id: 'p3',
        product_name: 'C',
        warehouse_id: 'w2',
        warehouse_name: 'Shop',
        quantity: -1,
        unit_cost: 4,
        total_value: -4,
        product_deleted: true,
      },
    ],
    total_value: 6,
    valuation_method: 'weighted_average',
  });

  it('keeps the server value of stock sold below zero and flags missing costs', () => {
    expect(report.total).toBe(6);
    expect(report.rows[2]?.value).toBe(-4);
    expect(report.rows.map((r) => r.status)).toEqual(['valued', 'no_cost', 'negative']);
    expect(report.rows[1]?.productName).toBe('Product unavailable');
    expect(countByStatus(report.rows)).toEqual({ valued: 1, no_cost: 1, negative: 1 });
    expect(report.rows.map((r) => r.deleted)).toEqual([false, false, true]);
  });

  it('keeps the total of an incomplete report, which covers stock it does not list', () => {
    const partial = normalizeValuation({
      rows: [
        { product_id: 'p1', quantity: 2, unit_cost: 5, total_value: 10 },
        { product_id: 'p3', quantity: -1, unit_cost: 4, total_value: -4 },
      ],
      total_value: 106,
      incomplete: true,
    });
    expect(partial.total).toBe(106);
    expect(partial.incomplete).toBe(true);
  });

  it('groups by warehouse and filters', () => {
    expect(valueByWarehouse(report.rows).map((w) => [w.name, w.value, w.lines])).toEqual([
      ['Main', 10, 2],
      ['Shop', -4, 1],
    ]);
    expect(filterValuation(report.rows, { query: '', warehouseId: 'w2', status: '' })).toHaveLength(
      1,
    );
    expect(
      filterValuation(report.rows, { query: 'a', warehouseId: '', status: 'valued' }),
    ).toHaveLength(1);
  });
});

describe('cost of goods sold', () => {
  it('compares the same number of company days across leap day and skips open periods', () => {
    expect(previousCogsPeriod({ from: '2024-03-01', to: '2024-03-02' })).toEqual({
      from: '2024-02-28',
      to: '2024-02-29',
    });
    expect(previousCogsPeriod({ from: '', to: '2024-03-01' })).toBeNull();
    expect(previousCogsPeriod({ from: '2024-02-30', to: '2024-03-01' })).toBeNull();
  });

  it('sums signed minor units and avoids phantom averages after fractional returns', () => {
    const report = normalizeCogs({
      rows: [
        { units_sold: 0.1, cogs: 0.111, category: 'Parts' },
        { units_sold: 0.2, cogs: 0.222, category: 'Parts' },
        { units_sold: -0.3, cogs: -0.311, category: 'Parts' },
      ],
    });
    expect(summarizeCogs(report.rows, 3)).toMatchObject({ units: 0, cogs: 0.022 });
    expect(cogsByCategory(report.rows, 3)[0]?.cogs).toBe(0.022);
  });
  it('turns presets into company-day windows', () => {
    expect(cogsWindow('30', '2026-11-28')).toEqual({ from: '2026-10-30', to: '2026-11-28' });
    expect(cogsWindow('year', '2026-11-28')).toEqual({ from: '2026-01-01', to: '2026-11-28' });
    expect(cogsWindow('all', '2026-11-28')).toEqual({ from: '', to: '' });
  });

  it('summarizes, filters and groups by category', () => {
    const report = normalizeCogs({
      rows: [
        {
          product_id: 'a',
          product_name: 'Tea',
          sku: 'T',
          category: 'Drinks',
          units_sold: 10,
          cogs: 20,
          avg_unit_cost: 2,
        },
        {
          product_id: 'b',
          product_name: 'Cake',
          sku: 'C',
          category: '',
          units_sold: 5,
          cogs: 15,
          avg_unit_cost: 3,
        },
        {
          product_id: 'c',
          product_name: 'Coffee',
          sku: 'CF',
          category: 'Drinks',
          units_sold: 5,
          cogs: 25,
          avg_unit_cost: 5,
        },
      ],
      total_cogs: 60,
      truncated: true,
    });
    expect(report.truncated).toBe(true);
    expect(summarizeCogs(report.rows)).toEqual({
      cogs: 60,
      units: 20,
      products: 3,
      avgUnitCost: 3,
    });
    expect(cogsByCategory(report.rows).map((c) => [c.name, c.cogs])).toEqual([
      ['Drinks', 45],
      ['Uncategorized', 15],
    ]);
    expect(
      filterCogs(report.rows, { query: 'c', category: 'Drinks' }).map((r) => r.productId),
    ).toEqual(['c']);
  });
});

describe('landed costs', () => {
  it('rounds each amount before adding it to the displayed total', () => {
    const lines = [
      { type: 'duty' as const, amount: '1.005', description: '' },
      { type: 'freight' as const, amount: '2.005', description: '' },
    ];
    expect(draftTotal(lines, 2)).toBe(3.02);
    expect(draftTotal(lines, 3)).toBe(3.01);
    expect(
      buildLandedCostPayload({ receiptId: 'r1', method: 'by_value', reference: '', lines }),
    ).toMatchObject({ ok: true, payload: { costs: [{ amount: 1.01 }, { amount: 2.01 }] } });
  });

  it('builds the payload, dropping blank lines and rounding', () => {
    const built = buildLandedCostPayload({
      receiptId: 'gr1',
      method: 'by_quantity',
      reference: ' BL-7 ',
      lines: [
        { type: 'freight', description: ' Truck ', amount: '10.005' },
        { type: 'duty', description: '', amount: '' },
      ],
    });
    expect(built).toEqual({
      ok: true,
      payload: {
        goods_receipt_id: 'gr1',
        allocation_method: 'by_quantity',
        bill_reference: 'BL-7',
        costs: [{ cost_type: 'freight', description: 'Truck', amount: 10.01 }],
      },
    });
  });

  it('refuses incomplete drafts', () => {
    const lines = [{ type: 'freight' as const, description: '', amount: '5' }];
    expect(
      buildLandedCostPayload({ receiptId: '', method: 'by_value', reference: '', lines }).ok,
    ).toBe(false);
    expect(
      buildLandedCostPayload({
        receiptId: 'g',
        method: 'by_value',
        reference: '',
        lines: [{ ...lines[0]!, amount: '-1' }],
      }),
    ).toEqual({ ok: false, error: 'Every cost needs an amount above zero.', line: 0 });
    expect(
      buildLandedCostPayload({
        receiptId: 'g',
        method: 'by_value',
        reference: '',
        lines: [{ ...lines[0]!, amount: '' }],
      }).ok,
    ).toBe(false);
    expect(
      buildLandedCostPayload({
        receiptId: 'g',
        method: 'by_value',
        reference: '',
        lines: [{ ...lines[0]!, amount: '0.001' }],
      }).ok,
    ).toBe(false);
    expect(draftTotal([...lines, { ...lines[0]!, amount: 'x' }])).toBe(5);
  });

  it('names the cost whose amount rounds to nothing', () => {
    const line = { type: 'freight' as const, description: '', amount: '5' };
    expect(
      buildLandedCostPayload({
        receiptId: 'g',
        method: 'by_value',
        reference: '',
        lines: [line, { ...line, amount: '' }, { ...line, amount: '0.001' }],
      }),
    ).toEqual({ ok: false, error: 'Amounts must be at least 0.01.', line: 2 });
    expect(
      buildLandedCostPayload({ receiptId: '', method: 'by_value', reference: '', lines: [line] }),
    ).toEqual({
      ok: false,
      error: 'Pick the received goods receipt.',
    });
  });

  it('reads stored allocations, as JSON text too', () => {
    const detail = readLandedCostDetail(
      JSON.stringify({
        method: 'by_value',
        costs: [{ cost_type: 'duty', amount: 7 }],
        allocations: [
          { product_id: 'p', allocated_cost: 7, allocation_ratio: 1, capitalized: true },
        ],
      }),
    );
    expect(detail.costs).toEqual([{ type: 'duty', description: '', amount: 7 }]);
    expect(detail.allocations[0]).toMatchObject({
      productId: 'p',
      allocated: 7,
      ratio: 1,
      capitalized: true,
    });
    expect(readLandedCostDetail('not json').allocations).toEqual([]);
    expect(currencyDecimals('JPY')).toBe(0);
    expect(currencyDecimals(undefined)).toBe(2);
  });
});

describe('receiving', () => {
  const lines = openLines([
    { id: 'l1', product_id: 'p1', quantity: 10, received_quantity: 4, unit_price: 2 },
    { id: 'l2', product_id: 'p2', quantity: 3, received_quantity: 0, unit_price: 5 },
    { id: 'l3', product_id: 'p3', quantity: 1, received_quantity: 1, unit_price: 9 },
  ]);
  const plain = () => ({ serial: false, batch: false });

  it('works out what is still due', () => {
    expect(lines.map((l) => l.remaining)).toEqual([6, 3, 0]);
  });

  it('uses line discounts and the approved subtotal when estimating receipt value', () => {
    const discounted = openLines(
      [
        { id: 'l1', product_id: 'p1', quantity: 2, unit_price: 100, line_total: 180 },
        { id: 'l2', product_id: 'p2', quantity: 1, unit_price: 120, line_total: 120 },
      ],
      { id: 'po1', subtotal: 270 },
    );
    const entries = new Map([['l1', { ...EMPTY_ENTRY, quantity: '1' }]]);
    expect(receivingValue(discounted, entries, plain)).toBe(81);
  });

  it('removes tax from each affected line when estimating a tax-inclusive PO receipt', () => {
    const discounted = openLines(
      [
        { id: 'l1', product_id: 'p1', quantity: 2, line_total: 110, tax_amount: 9 },
        { id: 'l2', product_id: 'p2', quantity: 1, line_total: 200, tax_amount: 0 },
      ],
      { id: 'po1', subtotal: 270, discount_total: 31, tax_total: 9, currency: 'USD' },
    );
    const entries = new Map([['l1', { ...EMPTY_ENTRY, quantity: '1' }]]);
    expect(receivingValue(discounted, entries, plain)).toBe(45);
  });

  it('uses the company calendar for receipt inputs', () => {
    const at = new Date('2026-11-28T23:30:00Z');
    expect(companyReceiptDay('Africa/Cairo', at)).toBe('2026-11-29');
    expect(companyReceiptDay('America/Chicago', at)).toBe('2026-11-28');
    expect(companyReceiptDay('invalid', at)).toBe('2026-11-28');
  });

  it('builds a purchase order receipt from the entered lines', () => {
    const entries = new Map([
      ['l1', { ...EMPTY_ENTRY, quantity: '6' }],
      ['l2', { ...EMPTY_ENTRY, quantity: '0' }],
    ]);
    const built = buildReceiveOrderPayload({
      receiptId: 'r1',
      orderId: 'po1',
      warehouseId: 'w1',
      date: '2026-11-28',
      notes: '',
      lines: lines.slice(0, 2),
      entries,
      trackingOf: plain,
      labelOf: (l: OpenLine) => l.productId,
    });
    expect(built).toEqual({
      ok: true,
      payload: {
        receipt_id: 'r1',
        purchase_order_id: 'po1',
        warehouse_id: 'w1',
        received_date: '2026-11-28',
        lines: [{ po_line_id: 'l1', quantity: 6 }],
      },
    });
    expect(receivingValue(lines, entries, plain)).toBe(12);
  });

  it('checks quantities and tracking', () => {
    const base = {
      receiptId: 'r',
      orderId: 'po',
      warehouseId: 'w',
      date: '',
      notes: '',
      lines: lines.slice(0, 1),
      labelOf: () => 'Widget',
    };
    expect(
      buildReceiveOrderPayload({
        ...base,
        entries: new Map([['l1', { ...EMPTY_ENTRY, quantity: '7' }]]),
        trackingOf: plain,
      }),
    ).toMatchObject({ ok: true, payload: { lines: [{ po_line_id: 'l1', quantity: 7 }] } });
    expect(
      buildReceiveOrderPayload({
        ...base,
        entries: new Map([['l1', { ...EMPTY_ENTRY, serials: 'A\nA' }]]),
        trackingOf: () => ({ serial: true, batch: false }),
      }),
    ).toEqual({
      ok: false,
      error: 'Widget: a serial number is listed twice.',
      field: 'serials',
      line: 'l1',
    });
    expect(
      buildReceiveOrderPayload({
        ...base,
        entries: new Map([['l1', { ...EMPTY_ENTRY, quantity: '2' }]]),
        trackingOf: () => ({ serial: false, batch: true }),
      }),
    ).toMatchObject({ ok: false, field: 'batch', line: 'l1' });
    expect(
      buildReceiveOrderPayload({
        ...base,
        warehouseId: '',
        entries: new Map([['l1', { ...EMPTY_ENTRY, quantity: '1' }]]),
        trackingOf: plain,
      }),
    ).toMatchObject({ ok: true, payload: { warehouse_id: '' } });
    const batch = buildReceiveOrderPayload({
      ...base,
      entries: new Map([
        ['l1', { ...EMPTY_ENTRY, quantity: '2', batch: ' B7 ', expiry: '2027-01-01' }],
      ]),
      trackingOf: () => ({ serial: false, batch: true }),
    });
    expect(batch.ok && batch.payload['lines']).toEqual([
      { po_line_id: 'l1', quantity: 2, batch_number: 'B7', expiry_date: '2027-01-01' },
    ]);
    expect(splitSerials(' a, b\n\nc ')).toEqual(['a', 'b', 'c']);
  });

  it('builds a quick receipt and asks for what is missing', () => {
    const line = {
      key: 'k',
      productId: 'p1',
      variantId: 'v1',
      unitCost: '2.5',
      entry: { ...EMPTY_ENTRY, quantity: '4' },
    };
    const base = {
      receiptId: 'r',
      supplierId: 's',
      warehouseId: 'w',
      date: '',
      reference: ' INV-9 ',
      notes: '',
      trackingOf: plain,
    };
    expect(buildQuickReceivePayload({ ...base, lines: [line] })).toEqual({
      ok: true,
      payload: {
        receipt_id: 'r',
        supplier_id: 's',
        warehouse_id: 'w',
        reference: 'INV-9',
        lines: [{ product_id: 'p1', variant_id: 'v1', quantity: 4, unit_cost: 2.5 }],
      },
    });
    expect(buildQuickReceivePayload({ ...base, supplierId: '', lines: [line] })).toMatchObject({
      ok: false,
      field: 'supplier',
    });
    expect(buildQuickReceivePayload({ ...base, warehouseId: '', lines: [line] })).toMatchObject({
      ok: true,
      payload: { warehouse_id: '' },
    });
    expect(buildQuickReceivePayload({ ...base, lines: [{ ...line, unitCost: '' }] })).toEqual({
      ok: false,
      error: 'Line 1: enter the unit cost (zero for free goods).',
      field: 'cost',
      line: 'k',
    });
    expect(
      buildQuickReceivePayload({ ...base, lines: [{ ...line, entry: EMPTY_ENTRY }] }),
    ).toMatchObject({ ok: false, field: 'quantity', line: 'k' });
    expect(
      buildQuickReceivePayload({
        ...base,
        trackingOf: () => ({ serial: true, batch: false }),
        lines: ['a', 'b'].map((key) => ({
          ...line,
          key,
          entry: { ...EMPTY_ENTRY, serials: 'SN-7' },
        })),
      }),
    ).toMatchObject({ ok: false, field: 'serials', line: 'b' });
    expect(buildQuickReceivePayload({ ...base, lines: [{ ...line, productId: '' }] })).toEqual({
      ok: false,
      error: 'Line 1: choose an item or remove this line.',
      field: 'item',
      line: 'k',
    });
  });
});

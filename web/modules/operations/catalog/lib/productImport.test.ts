/**
 * @vitest-environment happy-dom
 */
import JSZip from 'jszip';
import { describe, expect, it } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';
import {
  autoMapProductHeaders,
  buildProductImportItems,
  duplicateImportTargets,
  locationStockColumnOf,
  parseCsvTable,
  parseXlsxTable,
  PRODUCT_TEMPLATE_CSV,
  productImportFields,
  productTemplateCsv,
  unreadableCells,
} from './productImport';

describe('productImport CSV & XLSX parsing', () => {
  it('rejects broken CSV quotes, extra values, and duplicate destination mappings', () => {
    expect(() => parseCsvTable('name,sku\n"broken,SKU')).toThrow(/quote/i);
    expect(() => parseCsvTable('name,sku\nMug,M1,4')).toThrow(/more columns/i);
    const headers = ['name', 'title', 'stock:Main', 'Stock:main'];
    expect(duplicateImportTargets(headers, ['name', 'name', '', ''])).toEqual([
      'title',
      'Stock:main',
    ]);
    expect(unreadableCells(['stock:Main'], [['oops'], ['-2'], ['0']], [''])).toHaveLength(2);
  });

  it('reads a classification code, and its list from the column name', () => {
    const items = (csv: string) => {
      const { headers, rows } = parseCsvTable(csv);
      return buildProductImportItems(headers, rows, autoMapProductHeaders(headers));
    };
    expect(items('name,HS code\nTea,0902.30\nCup,')).toEqual([
      { name: 'Tea', item_code: '0902.30', item_code_list: 'hs' },
      { name: 'Cup' },
    ]);
    expect(items('name,HS code,Code list\nTea,50201706,unspsc')[0]).toMatchObject({
      item_code: '50201706',
      item_code_list: 'unspsc',
    });
    expect(items('name,Classification code\nTea,T-9')[0]).toEqual({
      name: 'Tea',
      item_code: 'T-9',
    });
  });

  it('parses RFC-4180 CSV with quoted commas, escaped quotes, and BOM', () => {
    const csv = [
      '\uFEFF"Product Name",SKU,Price,"stock:Downtown","stock:Mall Kiosk"',
      '"Espresso, ""Dark Roast""",COF-01,$14.50,30,12',
      'Croissant,BAK-02,3.75,15,8',
    ].join('\r\n');

    const table = parseCsvTable(csv);
    expect(table.headers).toEqual([
      'Product Name',
      'SKU',
      'Price',
      'stock:Downtown',
      'stock:Mall Kiosk',
    ]);
    expect(table.rows).toHaveLength(2);
    expect(table.rows[0]?.[0]).toBe('Espresso, "Dark Roast"');

    const mapping = autoMapProductHeaders(table.headers);
    expect(mapping).toEqual(['name', 'sku', 'price', '', '']);
    expect(locationStockColumnOf('stock:Downtown')).toBe('Downtown');
    expect(locationStockColumnOf('stock:Mall Kiosk')).toBe('Mall Kiosk');
    expect(locationStockColumnOf('Price')).toBeNull();

    const items = buildProductImportItems(table.headers, table.rows, mapping);
    expect(items).toEqual([
      {
        name: 'Espresso, "Dark Roast"',
        sku: 'COF-01',
        price: 14.5,
        stock_by_location: { Downtown: 30, 'Mall Kiosk': 12 },
      },
      {
        name: 'Croissant',
        sku: 'BAK-02',
        price: 3.75,
        stock_by_location: { Downtown: 15, 'Mall Kiosk': 8 },
      },
    ]);
  });

  it('auto-maps the downloadable CSV template cleanly', () => {
    const table = parseCsvTable(PRODUCT_TEMPLATE_CSV);
    const mapping = autoMapProductHeaders(table.headers);
    expect(mapping).toContain('name');
    expect(mapping).toContain('sku');
    expect(mapping).toContain('barcode');
    expect(mapping).toContain('category_name');
    expect(mapping).toContain('price');
    expect(mapping).toContain('cost_price');
    expect(mapping).toContain('initial_stock');
    expect(mapping).toContain('warehouse_name');
    const items = buildProductImportItems(table.headers, table.rows, mapping);
    expect(items).toHaveLength(3);
    expect(items[0]).toMatchObject({
      name: 'Arabica Espresso Beans 1kg',
      sku: 'COF-ESP-001',
      price: 24.5,
      initial_stock: 40,
      warehouse_name: 'Main Store',
    });
  });

  it('parses minimal .xlsx workbooks via JSZip', async () => {
    const zip = new JSZip();
    zip.file(
      'xl/sharedStrings.xml',
      `<?xml version="1.0" encoding="UTF-8"?>
       <sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
         <si><t>name</t></si>
         <si><t>sku</t></si>
         <si><t>price</t></si>
         <si><t>Matcha Latte</t></si>
         <si><t>TEA-001</t></si>
       </sst>`,
    );
    zip.file(
      'xl/worksheets/sheet1.xml',
      `<?xml version="1.0" encoding="UTF-8"?>
       <worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
         <sheetData>
           <row r="1">
             <c r="A1" t="s"><v>0</v></c>
             <c r="B1" t="s"><v>1</v></c>
             <c r="C1" t="s"><v>2</v></c>
           </row>
           <row r="2">
             <c r="A2" t="s"><v>3</v></c>
             <c r="B2" t="s"><v>4</v></c>
             <c r="C2"><v>5.25</v></c>
           </row>
         </sheetData>
       </worksheet>`,
    );
    const buffer = await zip.generateAsync({ type: 'arraybuffer' });
    const table = await parseXlsxTable(buffer);
    expect(table.headers).toEqual(['name', 'sku', 'price']);
    expect(table.rows).toEqual([['Matcha Latte', 'TEA-001', '5.25']]);
  });

  it('reads the tax category and the tax rate, with or without its sign', () => {
    const { headers, rows } = parseCsvTable(
      'name,Tax category,VAT %,Weight\nRice,Food,5%,1\nBook,exempt,0,2\nToy,,,3',
    );
    const mapping = autoMapProductHeaders(headers);
    expect(mapping).toEqual(['name', 'tax_category', 'tax_rate', '']);
    expect(buildProductImportItems(headers, rows, mapping)).toEqual([
      { name: 'Rice', tax_category: 'Food', tax_rate: 5 },
      { name: 'Book', tax_category: 'exempt', tax_rate: 0 },
      { name: 'Toy' },
    ]);
    expect(unreadableCells(headers, [['Rice', '', 'five', '']], mapping)).toEqual([
      'Row 1, Tax rate (%): "five" is not a number.',
    ]);
    // A column named VAT may hold amounts, so it is not taken for a rate unasked.
    expect(autoMapProductHeaders(['VAT', 'Tax', 'Tax rate', 'Price'])).toEqual([
      '',
      '',
      'tax_rate',
      'price',
    ]);
    const percent = autoMapProductHeaders(['name', 'price']);
    expect(unreadableCells(['name', 'price'], [['Rice', '5%']], percent)).toEqual([
      'Row 1, Selling price: "5%" is not a number.',
    ]);
  });

  it('reads a workbook cell that shows 14% as 14', async () => {
    const zip = new JSZip();
    zip.file(
      'xl/styles.xml',
      `<styleSheet><numFmts count="1"><numFmt numFmtId="164" formatCode="0.0%"/></numFmts>
       <cellStyleXfs><xf numFmtId="9"/></cellStyleXfs>
       <cellXfs><xf numFmtId="0"/><xf numFmtId="9"/><xf numFmtId="164"/></cellXfs></styleSheet>`,
    );
    const cells = ['<v>14</v>', '<v>0.14</v>', '<v>0.055</v>', '<v>0</v>'];
    zip.file(
      'xl/worksheets/sheet1.xml',
      `<worksheet><sheetData>
         <row><c r="A1" t="inlineStr"><is><t>Name</t></is></c><c r="B1" t="inlineStr"><is><t>Tax rate</t></is></c></row>
         ${cells.map((cell, i) => `<row><c r="A${i + 2}" t="inlineStr"><is><t>P${i}</t></is></c><c r="B${i + 2}" s="${Math.min(i, 2)}">${cell}</c></row>`).join('')}
       </sheetData></worksheet>`,
    );
    const { headers, rows } = await parseXlsxTable(
      await zip.generateAsync({ type: 'arraybuffer' }),
    );
    expect(rows.map((row) => row[1])).toEqual(['14', '14%', '5.5%', '0%']);
    const items = buildProductImportItems(headers, rows, autoMapProductHeaders(headers));
    expect(items.map((item) => item.tax_rate)).toEqual([14, 14, 5.5, 0]);
  });

  it('reads supplier, reordering and tracking columns and names the cells it cannot read', () => {
    const headers = [
      'Name',
      'Supplier',
      'Lead time',
      'Reorder qty',
      'Track batches',
      'Track serials',
    ];
    const mapping = autoMapProductHeaders(headers);
    expect(mapping).toEqual([
      'name',
      'supplier_name',
      'lead_time_days',
      'reorder_quantity',
      'track_batches',
      'track_serial_numbers',
    ]);
    const good = [['Milk', 'DC-1', '7', '24', 'Yes', 'no']];
    expect(unreadableCells(headers, good, mapping)).toEqual([]);
    expect(buildProductImportItems(headers, good, mapping)).toEqual([
      {
        name: 'Milk',
        supplier_name: 'DC-1',
        lead_time_days: 7,
        reorder_quantity: 24,
        track_batches: true,
        track_serial_numbers: false,
      },
    ]);
    expect(unreadableCells(headers, [['Milk', '', '7 days', '', 'maybe', '']], mapping)).toEqual([
      'Row 1, Lead time in days: "7 days" is not a number.',
      'Row 1, Track batches (yes/no): "maybe" is not yes or no.',
    ]);
  });
});

describe('the company’s own product fields', () => {
  const own: readonly ErpEntityField[] = [
    { key: 'custom_fields.shelf', label: 'Shelf, aisle', type: 'text', required: true },
    { key: 'custom_fields.weight', label: 'Weight', type: 'number' },
    { key: 'custom_fields.checked', label: 'Checked on', type: 'date' },
    {
      key: 'custom_fields.season',
      label: 'Season',
      type: 'enum',
      options: [
        { value: 'Summer', label: 'Summer' },
        { value: 'Winter', label: 'Winter' },
      ],
    },
  ];

  it('reads them from columns named after them, typed', () => {
    const headers = ['name', 'Shelf, aisle', 'weight', 'Checked on', 'Season'];
    const mapping = autoMapProductHeaders(headers, own);
    expect(mapping).toEqual([
      'name',
      'custom_fields.shelf',
      'custom_fields.weight',
      'custom_fields.checked',
      'custom_fields.season',
    ]);
    const rows = [
      ['Tea', 'B4', '1,200', '2026-03-31', 'winter'],
      ['Salt', '', 'heavy', '31/03/2026', 'Spring'],
    ];
    const items = buildProductImportItems(headers, rows, mapping, own);
    expect(items[0]).toEqual({
      name: 'Tea',
      custom_fields: { shelf: 'B4', weight: 1200, checked: '2026-03-31', season: 'Winter' },
    });
    expect(unreadableCells(headers, rows, mapping, own)).toEqual([
      'Row 2, Weight: "heavy" is not a number.',
      'Row 2, Checked on: "31/03/2026" is not a date like 2026-01-31.',
      'Row 2, Season: "Spring" is not one of: Summer, Winter.',
    ]);
  });

  it('offers them in the column list and the template', () => {
    expect(
      productImportFields(own)
        .slice(-4)
        .map((f) => f.label),
    ).toEqual(['Shelf, aisle (required)', 'Weight', 'Checked on', 'Season']);
    const { headers, rows } = parseCsvTable(productTemplateCsv(own));
    expect(headers.slice(-4)).toEqual(['Shelf, aisle', 'Weight', 'Checked on', 'Season']);
    expect(rows.every((row) => row.length === headers.length)).toBe(true);
    expect(productTemplateCsv([])).toBe(PRODUCT_TEMPLATE_CSV);
  });
});

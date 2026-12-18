import { describe, expect, it } from 'vitest';
import JSZip from 'jszip';
import type { CurrencyCode, Product } from '../types';
import {
  buildProductsWorkbook,
  columnName,
  moneyCellValue,
  productsToXlsx,
  safeSheetName,
} from './xlsxExport';
import { productsToJson } from './productsJson';
import { parseProductsJson } from './jsonImport';
import { readXlsx, sheetToParsed } from './xlsxImport';
import { buildProducts, guessMapping } from './csvImport';
import { scanXml } from './xmlScan';

const SAMPLE: Product[] = [
  {
    id: 'p1',
    name: 'Basmati Rice 5kg',
    nameAr: 'أرز بسمتي',
    price: 28995,
    oldPrice: 32500,
    packQty: 5,
    unit: 'kg',
    sku: '000417',
    barcode: '6221031234569',
    category: 'Grocery',
    brand: 'Golden Field',
    origin: 'India',
    note: 'Offer while stocks last',
    validFrom: '2026-09-12',
    validUntil: '2026-09-18',
    multiBuy: { qty: 2, price: 55000, label: '2 for 550' },
    copies: 3,
  },
  {
    id: 'p2',
    name: 'Men Cotton T-Shirt',
    price: 34900,
    sizes: ['S', 'M', 'L', 'XL'],
    barcode: '6291041500213',
  },
];

function partOf(parts: ReturnType<typeof buildProductsWorkbook>, path: string): string {
  const part = parts.find((entry) => entry.path === path);
  if (!part) throw new Error(`missing ${path}`);
  return part.content;
}

async function toBuffer(bytes: Uint8Array): Promise<ArrayBuffer> {
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
}

/** Products back out of a workbook, through the same steps the dialog uses. */
async function roundTrip(products: Product[], currency: CurrencyCode): Promise<Product[]> {
  const bytes = await productsToXlsx(products, currency);
  const workbook = await readXlsx(await toBuffer(bytes));
  const parsed = sheetToParsed(workbook.sheets[0]!);
  let next = 0;
  return buildProducts(
    parsed.rows,
    guessMapping(parsed.headers),
    currency,
    () => `p${(next += 1)}`,
    'en-GB',
    parsed.rowNumbers,
  ).products;
}

describe('columnName', () => {
  it('numbers columns the way a spreadsheet does', () => {
    expect(columnName(0)).toBe('A');
    expect(columnName(25)).toBe('Z');
    expect(columnName(26)).toBe('AA');
  });
});

describe('moneyCellValue', () => {
  it("writes exactly the currency's decimals", () => {
    expect(moneyCellValue(28995, 2)).toBe('289.95');
    expect(moneyCellValue(1250500, 3)).toBe('1250.500');
    expect(moneyCellValue(2500, 0)).toBe('2500');
    expect(moneyCellValue(-500, 2)).toBe('-5.00');
    expect(moneyCellValue(5, 2)).toBe('0.05');
  });
});

describe('safeSheetName', () => {
  it('removes what Excel refuses and caps the length', () => {
    expect(safeSheetName('Products')).toBe('Products');
    expect(safeSheetName('Sept 2026 / prices [draft]')).toBe('Sept 2026   prices  draft');
    expect(safeSheetName('x'.repeat(40))).toHaveLength(31);
    expect(safeSheetName('   ')).toBe('Products');
  });
});

describe('buildProductsWorkbook', () => {
  it('writes every part an .xlsx needs', () => {
    const parts = buildProductsWorkbook(SAMPLE, 'EGP');
    expect(parts.map((part) => part.path)).toEqual([
      '[Content_Types].xml',
      '_rels/.rels',
      'xl/workbook.xml',
      'xl/_rels/workbook.xml.rels',
      'xl/styles.xml',
      'xl/sharedStrings.xml',
      'xl/worksheets/sheet1.xml',
    ]);
    // Every part is well-formed XML with a single root element.
    for (const part of parts) {
      let depth = 0;
      let roots = 0;
      scanXml(part.content, {
        onOpen() {
          if (depth === 0) roots += 1;
          depth += 1;
        },
        onClose() {
          depth -= 1;
        },
      });
      expect({ path: part.path, depth, roots }).toEqual({
        path: part.path,
        depth: 0,
        roots: 1,
      });
    }
  });

  it('freezes the header row', () => {
    const sheet = partOf(buildProductsWorkbook(SAMPLE, 'EGP'), 'xl/worksheets/sheet1.xml');
    expect(sheet).toContain(
      '<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>',
    );
  });

  it('opens the sheet right to left only when asked', () => {
    const rtl = partOf(
      buildProductsWorkbook(SAMPLE, 'EGP', { rightToLeft: true }),
      'xl/worksheets/sheet1.xml',
    );
    expect(rtl).toContain('rightToLeft="1"');
    const ltr = partOf(buildProductsWorkbook(SAMPLE, 'EGP'), 'xl/worksheets/sheet1.xml');
    expect(ltr).not.toContain('rightToLeft');
  });

  it('writes prices as numbers and codes as text', () => {
    const parts = buildProductsWorkbook(SAMPLE, 'EGP');
    const sheet = partOf(parts, 'xl/worksheets/sheet1.xml');
    const shared = partOf(parts, 'xl/sharedStrings.xml');
    // Price is a bare numeric cell with the money style.
    expect(sheet).toContain('<c r="C2" s="2"><v>289.95</v></c>');
    // The SKU keeps its leading zero, so it must be a string cell.
    expect(shared).toContain('<t xml:space="preserve">000417</t>');
    const skuIndex = [...shared.matchAll(/<t xml:space="preserve">([^<]*)<\/t>/g)]
      .map((match) => match[1])
      .indexOf('000417');
    expect(sheet).toContain(`<c r="G2" s="3" t="s"><v>${skuIndex}</v></c>`);
    // A 13-digit barcode is a string too, so no reader rounds it.
    expect(sheet).not.toContain('<v>6221031234569</v>');
  });

  it("uses the currency's decimals in the number format", () => {
    expect(partOf(buildProductsWorkbook(SAMPLE, 'EGP'), 'xl/styles.xml')).toContain(
      'formatCode="0.00"',
    );
    expect(partOf(buildProductsWorkbook(SAMPLE, 'KWD'), 'xl/styles.xml')).toContain(
      'formatCode="0.000"',
    );
  });

  it('never emits a formula, so an injected value stays text', () => {
    const parts = buildProductsWorkbook(
      [
        {
          id: 'p1',
          name: '=HYPERLINK("http://evil.invalid","click")',
          price: 100,
        },
      ],
      'EGP',
    );
    const sheet = partOf(parts, 'xl/worksheets/sheet1.xml');
    expect(sheet).not.toContain('<f>');
    expect(sheet).not.toContain('<f ');
    expect(partOf(parts, 'xl/sharedStrings.xml')).toContain(
      '=HYPERLINK(&quot;http://evil.invalid&quot;,&quot;click&quot;)',
    );
  });

  it('escapes markup and drops characters XML forbids', () => {
    const parts = buildProductsWorkbook(
      [{ id: 'p1', name: 'Rice <5kg> & co', price: 100 }],
      'EGP',
    );
    expect(partOf(parts, 'xl/sharedStrings.xml')).toContain('Rice &lt;5kg&gt; &amp; co');
  });
});

describe('productsToXlsx round trip', () => {
  it('brings every product back unchanged', async () => {
    const back = await roundTrip(SAMPLE, 'EGP');
    expect(back).toEqual([
      { ...SAMPLE[0], id: 'p1' },
      { ...SAMPLE[1], id: 'p2' },
    ]);
  });

  it('keeps three-decimal prices exact', async () => {
    const dinars: Product[] = [{ id: 'p1', name: 'Rice', price: 1250500, oldPrice: 1400000 }];
    expect(await roundTrip(dinars, 'KWD')).toEqual([
      { id: 'p1', name: 'Rice', price: 1250500, oldPrice: 1400000 },
    ]);
  });

  it("keeps a barcode's leading zeros and full length", async () => {
    const coded: Product[] = [
      {
        id: 'p1',
        name: 'Rice',
        price: 100,
        barcode: '0012345678905',
        sku: '007',
      },
    ];
    expect(await roundTrip(coded, 'EGP')).toEqual(coded);
  });

  it('produces a real zip whose parts open by name', async () => {
    const bytes = await productsToXlsx(SAMPLE, 'EGP');
    const zip = await JSZip.loadAsync(await toBuffer(bytes));
    expect(Object.keys(zip.files)).toEqual(
      expect.arrayContaining([
        '[Content_Types].xml',
        'xl/workbook.xml',
        'xl/worksheets/sheet1.xml',
      ]),
    );
  });
});

describe('productsToJson', () => {
  it('round-trips every product, Arabic and deals included', async () => {
    const text = productsToJson(SAMPLE, 'EGP');
    const parsed = parseProductsJson(text);
    let next = 0;
    const back = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'EGP',
      () => `p${(next += 1)}`,
      'en-GB',
      parsed.rowNumbers,
    ).products;
    expect(back).toEqual([
      { ...SAMPLE[0], id: 'p1' },
      { ...SAMPLE[1], id: 'p2' },
    ]);
  });

  it("writes amounts with the currency's decimals", () => {
    const text = productsToJson([{ id: 'p1', name: 'Rice', price: 1250500 }], 'KWD');
    expect(JSON.parse(text).products[0].price).toBe('1250.500');
    expect(JSON.parse(text)).toMatchObject({
      app: 'pricetag-studio',
      kind: 'products',
      version: 1,
      currency: 'KWD',
    });
  });

  it('leaves out fields a product does not have', () => {
    const text = productsToJson([{ id: 'p1', name: 'Rice', price: 100 }], 'EGP');
    expect(Object.keys(JSON.parse(text).products[0])).toEqual(['name', 'price']);
  });
});

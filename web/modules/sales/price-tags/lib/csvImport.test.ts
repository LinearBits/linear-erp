import Papa from 'papaparse';
import { describe, expect, it } from 'vitest';
import type { Product } from '../types';
import {
  buildProducts,
  decodeCsvBytes,
  guessMapping,
  parseCsvText,
  productsToCsv,
  PRODUCT_FIELDS,
  SAMPLE_CSV,
} from './csvImport';

function idFactory(): () => string {
  let n = 0;
  return () => {
    n += 1;
    return `p${n}`;
  };
}

describe('parseCsvText', () => {
  it('strips a BOM before reading headers', () => {
    const parsed = parseCsvText('\uFEFFname,price\nApple,10');
    expect(parsed.headers).toEqual(['name', 'price']);
    expect(parsed.rows).toEqual([['Apple', '10']]);
    expect(parsed.error).toBeNull();
  });

  it('detects semicolon delimiters in European files', () => {
    const parsed = parseCsvText('name;price\nMilch;1,99\nKäse;12,50');
    expect(parsed.delimiter).toBe(';');
    expect(parsed.rows).toEqual([
      ['Milch', '1,99'],
      ['Käse', '12,50'],
    ]);
  });

  it('keeps commas inside quoted names', () => {
    const parsed = parseCsvText('name,price\n"Rice, Basmati 5kg",250');
    expect(parsed.rows[0]).toEqual(['Rice, Basmati 5kg', '250']);
  });

  it('skips blank lines and reports empty input without throwing', () => {
    expect(parseCsvText('name,price\n\n\nApple,10\n').rows).toHaveLength(1);
    expect(parseCsvText('').error).not.toBeNull();
  });

  it('numbers each data row by its spreadsheet row', () => {
    const parsed = parseCsvText('\nName,Price\r\nA,1\n\n ,\n"B\nsecond line",abc\nC,3\n');
    expect(parsed.headers).toEqual(['Name', 'Price']);
    expect(parsed.rows.map((row) => row[0])).toEqual(['A', 'B\nsecond line', 'C']);
    expect(parsed.rowNumbers).toEqual([3, 6, 7]);
  });

  it('still detects the delimiter when blank lines come first', () => {
    const parsed = parseCsvText('name;price\n\n\n\nMilch;1,99\n\nKäse;12,50');
    expect(parsed.delimiter).toBe(';');
    expect(parsed.rows).toEqual([
      ['Milch', '1,99'],
      ['Käse', '12,50'],
    ]);
    expect(parsed.rowNumbers).toEqual([5, 7]);
  });
});

describe('decodeCsvBytes', () => {
  const bytes = (...values: number[]) => new Uint8Array(values).buffer;
  const utf8 = (text: string) => new TextEncoder().encode(text);

  it('reads UTF-8 with or without a byte order mark', () => {
    expect(decodeCsvBytes(utf8('Name\nأرز,Käse').buffer)).toEqual({
      text: 'Name\nأرز,Käse',
      encoding: 'utf-8',
    });
    expect(decodeCsvBytes(bytes(0xef, 0xbb, 0xbf, ...utf8('Name,أرز'))).text).toBe('Name,أرز');
  });

  it('reads UTF-16 files that start with a byte order mark', () => {
    expect(decodeCsvBytes(bytes(0xff, 0xfe, 0x41, 0x00, 0x2c, 0x06))).toEqual({
      text: 'Aج',
      encoding: 'utf-16le',
    });
    expect(decodeCsvBytes(bytes(0xfe, 0xff, 0x00, 0x41, 0x06, 0x2c))).toEqual({
      text: 'Aج',
      encoding: 'utf-16be',
    });
  });

  it('reads an Arabic Windows (cp1256) CSV from Excel', () => {
    const decoded = decodeCsvBytes(
      bytes(
        ...utf8('Name,Price\n'),
        0xc3,
        0xd1,
        0xd2,
        0x20,
        0xc8,
        0xd3,
        0xe3,
        0xca,
        0xed,
        ...utf8(',10\n'),
      ),
    );
    expect(decoded).toEqual({
      text: 'Name,Price\nأرز بسمتي,10\n',
      encoding: 'windows-1256',
    });
    expect(decoded.text).not.toContain('\uFFFD');
  });

  it('reads a Western European (cp1252) CSV without Arabic look-alikes', () => {
    expect(
      decodeCsvBytes(
        bytes(...utf8('name;price\nK'), 0xe4, ...utf8('se;12,50\nCr'), 0xe8, ...utf8('me;3\n')),
      ),
    ).toEqual({
      text: 'name;price\nKäse;12,50\nCrème;3\n',
      encoding: 'windows-1252',
    });
  });

  it('keeps a UTF-8 file with one stray byte as UTF-8', () => {
    const decoded = decodeCsvBytes(bytes(...utf8('Name\nأرز بسمتي\nزيت عباد الشمس\n'), 0xff, 0x0a));
    expect(decoded.encoding).toBe('utf-8');
    expect(decoded.text).toContain('زيت عباد الشمس');
  });
});

describe('guessMapping', () => {
  it('guesses English headers', () => {
    const mapping = guessMapping([
      'Item Code',
      'Product Name',
      'Sale Price',
      'Was',
      'EAN',
      'Dept',
      'Size Run',
    ]);
    expect(mapping).toEqual({
      sku: 0,
      name: 1,
      price: 2,
      oldPrice: 3,
      barcode: 4,
      category: 5,
      sizes: 6,
    });
  });

  it('guesses Arabic headers', () => {
    const mapping = guessMapping(['الصنف', 'السعر', 'السعر القديم', 'الكمية', 'الوحدة', 'باركود']);
    expect(mapping).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
      packQty: 3,
      unit: 4,
      barcode: 5,
    });
  });

  it('prefers exact matches and never maps a column twice', () => {
    expect(guessMapping(['Old Price', 'Price'])).toEqual({
      oldPrice: 0,
      price: 1,
    });
    const mapping = guessMapping(['Price', 'Price 2']);
    expect(mapping.price).toBe(0);
    expect(Object.values(mapping)).toEqual([0]);
  });

  it('falls back to substring matches', () => {
    expect(guessMapping(['product name (en)'])).toEqual({ name: 0 });
  });

  it('reads Was Price and Old Price headers as the was price', () => {
    for (const header of ['Was Price', 'was_price', 'Old Price', 'oldPrice']) {
      expect(guessMapping(['Name', header, 'Price'])).toEqual({
        name: 0,
        oldPrice: 1,
        price: 2,
      });
    }
    // Without an exact price column, the was price must not become the price.
    expect(guessMapping(['Name', 'Was Price', 'Now Price'])).toEqual({
      name: 0,
      oldPrice: 1,
      price: 2,
    });
    expect(guessMapping(['Name', 'Old Price', 'Our Price'])).toEqual({
      name: 0,
      oldPrice: 1,
      price: 2,
    });
  });

  it('keeps Old Price ahead of Was Price when a file has both', () => {
    expect(guessMapping(['Name', 'Was Price', 'Old Price', 'Price'])).toEqual({
      name: 0,
      oldPrice: 2,
      price: 3,
    });
  });

  it('prefers the strongest synonym over the first matching column', () => {
    expect(guessMapping(['Description', 'Name', 'Price'])).toEqual({
      name: 1,
      price: 2,
    });
    expect(guessMapping(['SKU', 'Description', 'Product Name', 'Price'])).toEqual({
      sku: 0,
      name: 2,
      price: 3,
    });
    expect(guessMapping(['Product Name', 'Item'])).toEqual({ name: 0 });
    expect(guessMapping(['Description', 'Price'])).toEqual({
      name: 0,
      price: 1,
    });
  });

  it('maps a qualifier that names its own field next to a taken field', () => {
    expect(guessMapping(['Name', 'Price', 'Was Price'])).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
    });
    expect(guessMapping(['Name', 'Price', 'RRP Price'])).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
    });
    expect(guessMapping(['SKU', 'EAN Code', 'Name', 'Price'])).toEqual({
      sku: 0,
      barcode: 1,
      name: 2,
      price: 3,
    });
    expect(guessMapping(['Name', 'Price', 'UPC Code', 'Code'])).toEqual({
      name: 0,
      price: 1,
      barcode: 2,
      sku: 3,
    });
    expect(guessMapping(['Name', 'Weight', 'Weight Unit'])).toEqual({
      name: 0,
      packQty: 1,
      unit: 2,
    });
    expect(guessMapping(['الاسم', 'السعر', 'السعر قبل الخصم'])).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
    });
    expect(guessMapping(['اسم المنتج', 'سعر', 'سعر قبل الخصم'])).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
    });
  });

  it('leaves a column unmapped when its best match is already taken', () => {
    expect(guessMapping(['Name', 'Unit Price', 'Price'])).toEqual({
      name: 0,
      price: 2,
    });
    expect(guessMapping(['Name', 'Unit Price'])).toEqual({
      name: 0,
      price: 1,
    });
    expect(guessMapping(['Name', 'Price', 'Price per Unit'])).toEqual({
      name: 0,
      price: 1,
    });
    expect(guessMapping(['Name', 'Price', 'Sales Unit'])).toEqual({
      name: 0,
      price: 1,
      unit: 2,
    });
  });

  it('still maps the qualifier of a taken field to its own field', () => {
    expect(guessMapping(['Product Code', 'Product Name', 'Price'])).toEqual({
      sku: 0,
      name: 1,
      price: 2,
    });
    expect(guessMapping(['Product Name EN', 'Product Name AR'])).toEqual({
      name: 0,
      nameAr: 1,
    });
    expect(guessMapping(['Name', 'Product Name (Arabic)'])).toEqual({
      name: 0,
      nameAr: 1,
    });
    expect(guessMapping(['الاسم', 'كود المنتج', 'باركود المنتج'])).toEqual({
      name: 0,
      sku: 1,
      barcode: 2,
    });
  });

  it('is case, space and underscore insensitive', () => {
    expect(guessMapping(['PRODUCT_NAME', 'old_price', ' Bar Code '])).toEqual({
      name: 0,
      oldPrice: 1,
      barcode: 2,
    });
  });
});

describe('buildProducts', () => {
  it('parses European decimal-comma prices', () => {
    const parsed = parseCsvText('name;price\nMilch;1,99\nKäse;12,50');
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EUR', idFactory());
    expect(result.products.map((p) => p.price)).toEqual([199, 1250]);
    expect(result.issues).toEqual([]);
    expect(result.skipped).toBe(0);
  });

  it('skips rows without a name and counts them', () => {
    const result = buildProducts(
      [
        ['', '10'],
        ['Apple', '5'],
        ['   ', '7'],
      ],
      { name: 0, price: 1 },
      'EGP',
      idFactory(),
    );
    expect(result.skipped).toBe(2);
    expect(result.products).toHaveLength(1);
    expect(result.products[0]!.name).toBe('Apple');
    expect(result.products[0]!.price).toBe(500);
  });

  it('records an issue and uses price 0 for unparseable prices', () => {
    const result = buildProducts([['Apple', 'n/a']], { name: 0, price: 1 }, 'EGP', idFactory());
    expect(result.products[0]!.price).toBe(0);
    expect(result.issues).toEqual([
      { row: 1, field: 'price', message: expect.stringContaining('n/a') },
    ]);
  });

  it('labels issues and products with the spreadsheet row numbers it is given', () => {
    const parsed = parseCsvText('Name,Price\nA,1\n\n\nB,abc');
    const result = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'EGP',
      idFactory(),
      undefined,
      parsed.rowNumbers,
    );
    expect(result.sourceRows).toEqual([2, 5]);
    expect(result.issues).toEqual([
      { row: 5, field: 'price', message: 'Could not read price "abc"' },
    ]);
  });

  it('calls the crossed-out price the was price, as the editor does', () => {
    const result = buildProducts(
      [['Apple', '5', 'soon']],
      { name: 0, price: 1, oldPrice: 2 },
      'EGP',
      idFactory(),
    );
    expect(result.issues).toEqual([
      { row: 1, field: 'oldPrice', message: 'Could not read was price "soon"' },
    ]);
    expect(PRODUCT_FIELDS.find((field) => field.id === 'oldPrice')?.label).toBe('Was price');
  });

  it('numbers each product by its file row, like the row issues', () => {
    const result = buildProducts(
      [
        ['', '10'],
        ['Apple', 'n/a'],
        ['Pear', '5'],
      ],
      { name: 0, price: 1 },
      'EGP',
      idFactory(),
    );
    expect(result.products.map((product) => product.name)).toEqual(['Apple', 'Pear']);
    expect(result.sourceRows).toEqual([2, 3]);
    expect(result.issues.map((issue) => issue.row)).toEqual([2]);
  });

  it('normalises units in English and Arabic', () => {
    const rows = [
      ['A', 'كجم'],
      ['B', 'GM'],
      ['C', 'Litre'],
      ['D', 'pcs'],
      ['E', 'عبوة'],
      ['F', 'meter'],
      ['G', 'box'],
    ];
    const result = buildProducts(rows, { name: 0, unit: 1 }, 'EGP', idFactory());
    expect(result.products.map((p) => p.unit)).toEqual([
      'kg',
      'g',
      'l',
      'pc',
      'pack',
      'm',
      undefined,
    ]);
    expect(result.issues).toEqual([
      {
        row: 0,
        field: 'price',
        message: expect.stringContaining('No price column'),
      },
      { row: 7, field: 'unit', message: expect.stringContaining('box') },
    ]);
  });

  it('splits sizes on slash, comma, semicolon and pipe', () => {
    const result = buildProducts(
      [
        ['Shirt', 'S/M/L'],
        ['Jeans', '36, 38; 40 | 42'],
      ],
      { name: 0, sizes: 1 },
      'EGP',
      idFactory(),
    );
    expect(result.products[0]!.sizes).toEqual(['S', 'M', 'L']);
    expect(result.products[1]!.sizes).toEqual(['36', '38', '40', '42']);
  });

  it('strips spaces and dashes from barcodes and reads Arabic digits in quantities', () => {
    const result = buildProducts(
      [['Rice', '622 103-3001234', '٥']],
      { name: 0, barcode: 1, packQty: 2 },
      'EGP',
      idFactory(),
    );
    expect(result.products[0]!.barcode).toBe('6221033001234');
    expect(result.products[0]!.packQty).toBe(5);
  });

  it('drops a barcode a number format cut short and warns of a number cell missing a zero', () => {
    const result = buildProducts(
      [
        ['Rice', '6.22103E+12'],
        ['Cola', '36000291452'],
        ['Gum', '36000291452'],
      ],
      { name: 0, barcode: 1 },
      'USD',
      idFactory(),
      'en-US',
      [2, 3, 4],
      [new Set<number>(), new Set([1]), new Set<number>()],
    );
    expect(result.products.map((product) => product.barcode)).toEqual([
      undefined,
      '36000291452',
      '36000291452',
    ]);
    expect(result.issues.filter((issue) => issue.field === 'barcode')).toEqual([
      { row: 2, field: 'barcode', message: expect.stringContaining('cut short') },
      { row: 3, field: 'barcode', message: expect.stringContaining('UPC-A') },
    ]);
  });

  it('reads comma and Arabic decimal pack quantities without truncating', () => {
    const result = buildProducts(
      [
        ['Sunflower Oil 1,5L', '164,99', '1,5', 'l'],
        ['Olive Oil', '249,00', '0,75', 'l'],
        ['زيت', '164,99', '١٫٥', 'l'],
        ['Flour', '30,00', '1.500', 'g'],
        ['Rice', '90,00', '500 g', 'g'],
      ],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EGP',
      idFactory(),
    );
    expect(result.products.map((p) => p.packQty)).toEqual([1.5, 0.75, 1.5, 1.5, 500]);
    expect(result.products[0]!.price).toBe(16499);
    expect(result.issues).toEqual([]);
  });

  it('reads a three-decimal pack quantity the same way as the price column', () => {
    const result = buildProducts(
      [['Sunflower Oil 1.5L', '164.99', '1.500', 'l']],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EGP',
      idFactory(),
      'en-US',
    );
    expect(result.products[0]!.packQty).toBe(1.5);
    expect(result.products[0]!.price).toBe(16499);
    expect(result.issues).toEqual([]);
  });

  it('still groups thousands in the separator the locale does not use', () => {
    const dotGrouped = buildProducts(
      [['Mehl', '30,00', '1.500', 'g']],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EUR',
      idFactory(),
      'de-DE',
    );
    expect(dotGrouped.products[0]!.packQty).toBe(1500);

    const commaGrouped = buildProducts(
      [['Flour', '30.00', '1,500', 'g']],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EGP',
      idFactory(),
      'en-US',
    );
    expect(commaGrouped.products[0]!.packQty).toBe(1500);
  });

  it('caps the leading group so a long integer stays a decimal', () => {
    const result = buildProducts(
      [['Cable', '30.00', '1250,000', 'm']],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EGP',
      idFactory(),
      'en-US',
    );
    expect(result.products[0]!.packQty).toBe(1250);
  });

  it('applies the locale guard to multi-buy quantities too', () => {
    const result = buildProducts(
      [['Juice', '50.00', '1.500', '90.00']],
      { name: 0, price: 1, multiBuyQty: 2, multiBuyPrice: 3 },
      'EGP',
      idFactory(),
      'en-US',
    );
    expect(result.products[0]!.multiBuy).toEqual({ qty: 2, price: 9000 });
  });

  it('reads comma decimals in multi-buy quantities', () => {
    const result = buildProducts(
      [['Juice', '50.00', '2,6', '90.00']],
      { name: 0, price: 1, multiBuyQty: 2, multiBuyPrice: 3 },
      'EGP',
      idFactory(),
    );
    expect(result.products[0]!.multiBuy).toEqual({ qty: 3, price: 9000 });
  });

  it('threads the project locale into price parsing', () => {
    const result = buildProducts(
      [
        ['Cheese', '89.990'],
        ['Rice', '1250.000'],
      ],
      { name: 0, price: 1 },
      'EGP',
      idFactory(),
      'en-EG',
    );
    expect(result.products.map((p) => p.price)).toEqual([8999, 125000]);
    expect(result.issues).toEqual([]);
  });

  it('converts Arabic-Indic digits in barcodes and SKUs to Western digits', () => {
    const result = buildProducts(
      [['Rice', '٦٢٢١٠٣١٤٩٢١٠٥', 'REF-٤٢']],
      { name: 0, barcode: 1, sku: 2 },
      'EGP',
      idFactory(),
    );
    expect(result.products[0]!.barcode).toBe('6221031492105');
    expect(result.products[0]!.sku).toBe('REF-42');
  });

  it('records an import-level issue when no price column is mapped', () => {
    const result = buildProducts([['Apple', '5']], { name: 0 }, 'EGP', idFactory());
    expect(result.products[0]!.price).toBe(0);
    expect(result.issues).toEqual([
      {
        row: 0,
        field: 'price',
        message: expect.stringContaining('No price column'),
      },
    ]);
  });
});

describe('Gulf currencies', () => {
  it('parses three-decimal Bahraini and Omani prices', () => {
    const parsed = parseCsvText('name,price,old price\nLabneh,12.345,13.500\nDates,"1,250.500",');
    const mapping = guessMapping(parsed.headers);
    for (const currency of ['BHD', 'OMR'] as const) {
      const result = buildProducts(parsed.rows, mapping, currency, idFactory());
      expect(result.issues).toEqual([]);
      expect(result.products.map((p) => [p.price, p.oldPrice])).toEqual([
        [12345, 13500],
        [1250500, undefined],
      ]);
    }
  });

  it('parses Qatari prices written with Arabic numerals', () => {
    const parsed = parseCsvText('name,price\nقهوة,٤٩٫٩٩\nشاي,"١٬٢٥٠٫٥٠"');
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'QAR', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products.map((p) => p.price)).toEqual([4999, 125050]);
  });

  it('round-trips Omani rial prices through export', () => {
    const products: Product[] = [
      { id: 'a', name: 'Halwa', price: 2500, oldPrice: 3250 },
      { id: 'b', name: 'Frankincense', price: 1234567 },
    ];
    const parsed = parseCsvText(productsToCsv(products, 'OMR'));
    const result = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'OMR',
      idFactory(),
      'ar-OM',
    );
    expect(result.products.map((p) => [p.price, p.oldPrice])).toEqual([
      [2500, 3250],
      [1234567, undefined],
    ]);
  });
});

describe('productsToCsv round trip', () => {
  it('preserves name, price and barcode through export and re-import', () => {
    const products: Product[] = [
      {
        id: 'a',
        name: 'Basmati Rice 5kg',
        nameAr: 'أرز بسمتي',
        price: 28995,
        oldPrice: 32500,
        packQty: 5,
        unit: 'kg',
        barcode: '6221031234567',
        category: 'Grocery',
      },
      {
        id: 'b',
        name: 'Summer Dress',
        price: 65000,
        sizes: ['S', 'M', 'L'],
        barcode: '6291046000718',
        brand: 'Mobaco',
      },
    ];

    const csv = productsToCsv(products, 'EGP');
    const parsed = parseCsvText(csv);
    expect(parsed.headers).toEqual(PRODUCT_FIELDS.map((f) => f.id));

    const mapping = guessMapping(parsed.headers);
    const result = buildProducts(parsed.rows, mapping, 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.skipped).toBe(0);
    expect(result.products.map((p) => [p.name, p.price, p.barcode])).toEqual(
      products.map((p) => [p.name, p.price, p.barcode]),
    );
    expect(result.products[0]!.nameAr).toBe('أرز بسمتي');
    expect(result.products[0]!.unit).toBe('kg');
    expect(result.products[1]!.sizes).toEqual(['S', 'M', 'L']);
  });
});

describe('number cells', () => {
  const rows = [['Rice', '11.988', '14.5', '1.125', '2', '23.976', '3']];
  const mapping = { name: 0, price: 1, oldPrice: 2, packQty: 3, multiBuyQty: 4, multiBuyPrice: 5 };

  it('reads a real number as that number in a comma-decimal project', () => {
    for (const locale of ['de-DE', 'ar-MA', 'fr-FR']) {
      const numeric = [new Set([1, 2, 3, 4, 5])];
      const result = buildProducts(rows, mapping, 'EUR', idFactory(), locale, [2], numeric);
      expect(result.issues).toEqual([]);
      expect(result.products[0]).toMatchObject({
        price: 1199,
        oldPrice: 1450,
        packQty: 1.125,
        multiBuy: { qty: 2, price: 2398 },
      });
    }
  });

  it('still reads typed text by the project locale', () => {
    const result = buildProducts(
      rows,
      { name: 0, price: 1, packQty: 3 },
      'EUR',
      idFactory(),
      'de-DE',
    );
    expect(result.products[0]).toMatchObject({ price: 1198800, packQty: 1125 });
  });
});

describe('locale-sensitive round trips', () => {
  it('re-imports dinar prices exported from a comma-decimal project', () => {
    const products: Product[] = [
      {
        id: 'a',
        name: 'Tea',
        price: 5000,
        oldPrice: 1250,
        multiBuy: { qty: 2, price: 9500 },
      },
      { id: 'b', name: 'Kettle', price: 12500500 },
    ];
    const parsed = parseCsvText(productsToCsv(products, 'KWD'));
    for (const locale of ['ar-MA', 'de-DE', 'fr-FR']) {
      const result = buildProducts(
        parsed.rows,
        guessMapping(parsed.headers),
        'KWD',
        idFactory(),
        locale,
      );
      expect(result.issues).toEqual([]);
      expect(result.products.map((p) => [p.price, p.oldPrice, p.multiBuy?.price])).toEqual([
        [5000, 1250, 9500],
        [12500500, undefined, undefined],
      ]);
    }
  });

  it('flags a negative price instead of importing it', () => {
    const result = buildProducts(
      [['Juice', '-5', '-10']],
      { name: 0, price: 1, oldPrice: 2 },
      'EGP',
      idFactory(),
      'en-EG',
    );
    expect(result.products[0]!.price).toBe(0);
    expect(result.products[0]!.oldPrice).toBeUndefined();
    expect(result.issues.map((issue) => issue.field)).toEqual(['price', 'oldPrice']);
  });

  it('reads Arabic number marks by role in a Moroccan project', () => {
    const result = buildProducts(
      [
        ['زيت', '١٬٢٣٤', '١٫٥', 'l', '٤٩٫٩٠'],
        ['أرز', '١٫٢٥٠', '١٬٥٠٠', 'g', '١٬٠٠٠٫٥'],
      ],
      { name: 0, price: 1, packQty: 2, unit: 3, oldPrice: 4 },
      'MAD',
      idFactory(),
      'ar-MA',
    );
    expect(result.issues).toEqual([]);
    expect(result.products.map((p) => [p.price, p.packQty, p.oldPrice])).toEqual([
      [123400, 1.5, 4990],
      [125, 1500, 100050],
    ]);
  });

  it("keeps locale grouping for prices not in the export's shape", () => {
    const result = buildProducts(
      [
        ['Tea', '1.500', '1.500,250'],
        ['Kettle', '12.500.500', ''],
      ],
      { name: 0, price: 1, oldPrice: 2 },
      'KWD',
      idFactory(),
      'de-DE',
    );
    expect(result.products.map((p) => [p.price, p.oldPrice])).toEqual([
      [1500, 1500250],
      [12500500000, undefined],
    ]);
    const euro = buildProducts(
      [['Tea', '1.500']],
      { name: 0, price: 1 },
      'EUR',
      idFactory(),
      'de-DE',
    );
    expect(euro.products[0]!.price).toBe(150000);
  });

  it('flags quantities and prices written with a typographic minus', () => {
    const result = buildProducts(
      [['Juice', '\u22125', '\u22121']],
      { name: 0, price: 1, packQty: 2 },
      'EGP',
      idFactory(),
      'en-EG',
    );
    expect(result.products[0]!.price).toBe(0);
    expect(result.products[0]!.packQty).toBeUndefined();
    expect(result.issues.map((issue) => issue.field)).toEqual(['price', 'packQty']);
  });

  it('reads the Arabic comma in prices and quantities', () => {
    const result = buildProducts(
      [['زيت', '١٦٤،٩٩', '١،٥', 'l']],
      { name: 0, price: 1, packQty: 2, unit: 3 },
      'EGP',
      idFactory(),
      'ar-EG',
    );
    expect(result.products[0]!.price).toBe(16499);
    expect(result.products[0]!.packQty).toBe(1.5);
    expect(result.issues).toEqual([]);
  });
});

describe('productsToCsv formula cells', () => {
  it('neutralises cells a spreadsheet would run as a formula', () => {
    const products: Product[] = [
      { id: 'a', name: '=HYPERLINK("http://x","click")', price: 100 },
      { id: 'b', name: '+1+1', price: 100, note: '@SUM(A1)' },
      { id: 'c', name: '-20% Off', price: 100, category: '\tTabbed' },
    ];
    const csv = productsToCsv(products, 'EGP');
    const cells = Papa.parse<string[]>(csv).data.flat();
    expect(cells.filter((cell) => /^[=+\-@\t\r]/.test(cell))).toEqual([]);
    expect(csv).toContain(`"'=HYPERLINK(""http://x"",""click"")"`);
  });

  it('neutralises formula cells that span several lines', () => {
    const products: Product[] = [
      {
        id: 'a',
        name: '=HYPERLINK("http://x","click")\nline2',
        price: 100,
        note: '+1+1\nsecond',
      },
    ];
    const csv = productsToCsv(products, 'EGP');
    const cells = Papa.parse<string[]>(csv).data.flat();
    expect(cells.filter((cell) => /^[=+\-@\t\r]/.test(cell))).toEqual([]);
    const parsed = parseCsvText(csv);
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.products.map((p) => [p.name, p.note])).toEqual([
      ['=HYPERLINK("http://x","click")\nline2', '+1+1\nsecond'],
    ]);
  });

  it('restores the escaped values on re-import', () => {
    const products: Product[] = [
      { id: 'a', name: '=SUM(1,2)', price: 100, note: '@home' },
      { id: 'b', name: '+1 Free', price: 250, category: '-Sale' },
      { id: 'c', name: "'Quoted' name", price: 300 },
    ];
    const parsed = parseCsvText(productsToCsv(products, 'EGP'));
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products.map((p) => [p.name, p.price, p.note, p.category])).toEqual(
      products.map((p) => [p.name, p.price, p.note, p.category]),
    );
  });
});

describe('SAMPLE_CSV', () => {
  it('parses into 12 products with guessed columns', () => {
    const parsed = parseCsvText(SAMPLE_CSV);
    const mapping = guessMapping(parsed.headers);
    expect(parsed.headers.slice(0, 4)).toEqual(['Name', 'Arabic Name', 'Price', 'Was Price']);
    expect(mapping.name).toBe(0);
    expect(mapping.nameAr).toBe(1);
    expect(mapping.price).toBe(2);
    expect(mapping.oldPrice).toBe(3);
    expect(mapping.sizes).toBe(8);

    const result = buildProducts(parsed.rows, mapping, 'EGP', idFactory());
    expect(result.products).toHaveLength(12);
    expect(result.skipped).toBe(0);
    expect(result.issues).toEqual([]);
    expect(result.products.some((p) => p.sizes !== undefined)).toBe(true);
    expect(result.products.every((p) => p.price > 0)).toBe(true);
  });
});

describe('multi-buy columns', () => {
  it('guesses English and Arabic deal headers', () => {
    expect(guessMapping(['Name', 'Price', 'Deal Qty', 'Deal Price'])).toEqual({
      name: 0,
      price: 1,
      multiBuyQty: 2,
      multiBuyPrice: 3,
    });
    expect(guessMapping(['الصنف', 'السعر', 'الكمية العرض', 'سعر العرض'])).toEqual({
      name: 0,
      price: 1,
      multiBuyQty: 2,
      multiBuyPrice: 3,
    });
  });

  it('keeps a plain quantity column on the pack quantity', () => {
    const mapping = guessMapping(['Name', 'Price', 'Qty', 'Offer Qty']);
    expect(mapping.packQty).toBe(2);
    expect(mapping.multiBuyQty).toBe(3);
  });

  it('builds the deal only when both columns carry a value', () => {
    const parsed = parseCsvText(
      [
        'name,price,multibuy qty,multibuy price',
        'Juice 1L,50.00,2,90.00',
        'Milk 1L,38.50,,',
        'Rice 1kg,90.00,3,',
        'Pasta 500g,25.00,,40.00',
      ].join('\n'),
    );
    const mapping = guessMapping(parsed.headers);
    const result = buildProducts(parsed.rows, mapping, 'EGP', idFactory());

    expect(result.products[0]!.multiBuy).toEqual({ qty: 2, price: 9000 });
    expect(result.products[1]!.multiBuy).toBeUndefined();
    expect(result.products[2]!.multiBuy).toBeUndefined();
    expect(result.products[3]!.multiBuy).toBeUndefined();
    expect(result.issues).toEqual([
      {
        row: 3,
        field: 'multiBuyPrice',
        message: 'Multi-buy quantity without a deal price',
      },
      {
        row: 4,
        field: 'multiBuyQty',
        message: 'Multi-buy price without a deal quantity',
      },
    ]);
  });

  it('reports an unreadable deal quantity once', () => {
    const parsed = parseCsvText('name,price,deal qty,deal price\nJuice,50.00,many,90.00');
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.products[0]!.multiBuy).toBeUndefined();
    expect(result.issues).toHaveLength(1);
    expect(result.issues[0]!.field).toBe('multiBuyQty');
    expect(result.issues[0]!.message).toBe('Could not read multi-buy quantity "many"');
  });

  it('asks for a deal of at least two items, as the editor does', () => {
    const parsed = parseCsvText(
      [
        'name,price,deal qty,deal price',
        'Juice,50.00,1,8.00',
        'Water,5.00,0,4.00',
        'Soda,9.00,1.5,15.00',
      ].join('\n'),
    );
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.products.map((product) => product.multiBuy)).toEqual([
      undefined,
      undefined,
      { qty: 2, price: 1500 },
    ]);
    expect(result.issues).toEqual([
      {
        row: 1,
        field: 'multiBuyQty',
        message: 'Multi-buy quantity must be 2 or more, not "1"',
      },
      {
        row: 2,
        field: 'multiBuyQty',
        message: 'Multi-buy quantity must be 2 or more, not "0"',
      },
    ]);
    expect(PRODUCT_FIELDS.find((field) => field.id === 'multiBuyQty')?.hint).toContain('2 or more');
  });

  it('reads Eastern Arabic deal digits', () => {
    const parsed = parseCsvText('الصنف,السعر,الكمية العرض,سعر العرض\nعصير,٥٠٫٠٠,٢,٩٠٫٠٠');
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products[0]!.multiBuy).toEqual({ qty: 2, price: 9000 });
  });

  it('round-trips the deal through export and re-import', () => {
    const products: Product[] = [
      {
        id: 'a',
        name: 'Juice 1L',
        price: 5000,
        multiBuy: { qty: 2, price: 9000, label: 'Buy 1 Get 1 Free' },
      },
      { id: 'b', name: 'Milk 1L', price: 3850 },
    ];

    const csv = productsToCsv(products, 'EGP');
    expect(csv).toContain('Buy 1 Get 1 Free');

    const parsed = parseCsvText(csv);
    expect(parsed.headers).toContain('multiBuyLabel');

    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());

    expect(result.issues).toEqual([]);
    expect(result.products[0]!.multiBuy).toEqual({
      qty: 2,
      price: 9000,
      label: 'Buy 1 Get 1 Free',
    });
    expect(result.products[1]!.multiBuy).toBeUndefined();
  });

  it('leaves the headline off when the column is blank', () => {
    const parsed = parseCsvText(
      ['name,price,deal qty,deal price,deal headline', 'Juice 1L,50.00,2,90.00,   '].join('\n'),
    );
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());

    expect(result.products[0]!.multiBuy).toEqual({ qty: 2, price: 9000 });
  });
});

describe('offer date columns', () => {
  it('guess English and Arabic start and end headers', () => {
    expect(guessMapping(['Name', 'Price', 'Valid from', 'Valid until'])).toEqual({
      name: 0,
      price: 1,
      validFrom: 2,
      validUntil: 3,
    });
    expect(guessMapping(['Name', 'Start date', 'End date'])).toEqual({
      name: 0,
      validFrom: 1,
      validUntil: 2,
    });
    expect(guessMapping(['الصنف', 'من تاريخ', 'حتى تاريخ'])).toEqual({
      name: 0,
      validFrom: 1,
      validUntil: 2,
    });
    expect(guessMapping(['Name', 'Offer start (dd/mm)', 'Offer ends'])).toEqual({
      name: 0,
      validFrom: 1,
      validUntil: 2,
    });
  });

  it('do not claim unrelated headers', () => {
    expect(guessMapping(['Name', 'Imported from', 'Friends'])).toEqual({
      name: 0,
    });
  });

  it('store typed dates as ISO days and keep text they cannot read', () => {
    const parsed = parseCsvText(
      [
        'name,price,valid from,valid until',
        'Rice,10,2026-09-12,2026-09-18',
        'Oil,10,12/09/2026,18-09-2026',
        'Milk,10,12.09.2026,٠٣/١٠/٢٠٢٦',
        'Tea,10,,نهاية الأسبوع',
        'Salt,10,31/02/2026,While stocks last',
        'Sugar,10,,',
      ].join('\n'),
    );
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products.map((product) => [product.validFrom, product.validUntil])).toEqual([
      ['2026-09-12', '2026-09-18'],
      ['2026-09-12', '2026-09-18'],
      ['2026-09-12', '2026-10-03'],
      [undefined, 'نهاية الأسبوع'],
      ['31/02/2026', 'While stocks last'],
      [undefined, undefined],
    ]);
  });

  it("read dates that fit either way in the project locale's order", () => {
    const parsed = parseCsvText(
      ['name,price,valid from,valid until', 'Rice,10,09/10/2026,28/10/2026'].join('\n'),
    );
    const dates = (currency: 'USD' | 'EGP', locale?: string) =>
      buildProducts(
        parsed.rows,
        guessMapping(parsed.headers),
        currency,
        idFactory(),
        locale,
      ).products.map((product) => [product.validFrom, product.validUntil]);
    expect(dates('USD')).toEqual([['2026-09-10', '2026-10-28']]);
    expect(dates('USD', 'en-EG')).toEqual([['2026-10-09', '2026-10-28']]);
    expect(dates('EGP', 'en-US')).toEqual([['2026-09-10', '2026-10-28']]);
    expect(dates('EGP')).toEqual([['2026-10-09', '2026-10-28']]);
  });

  it('round-trip through export and re-import', () => {
    const products: Product[] = [
      {
        id: 'a',
        name: 'Rice',
        price: 1000,
        validFrom: '2026-09-12',
        validUntil: '2026-09-18',
      },
      { id: 'b', name: 'Tea', price: 500, validUntil: 'آخر أيام رمضان' },
    ];
    const parsed = parseCsvText(productsToCsv(products, 'EGP'));
    expect(parsed.headers).toContain('validFrom');
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.products.map((product) => [product.validFrom, product.validUntil])).toEqual([
      ['2026-09-12', '2026-09-18'],
      [undefined, 'آخر أيام رمضان'],
    ]);
  });
});

describe('print copies column', () => {
  it('maps the common print quantity headers to copies', () => {
    for (const header of [
      'Copies',
      'Print Qty',
      'Print quantity',
      'Qty to print',
      'Labels',
      'Facings',
      'Copies per product',
      'عدد النسخ',
      'نسخ',
    ]) {
      expect(guessMapping(['Name', 'Price', header]), header).toEqual({
        name: 0,
        price: 1,
        copies: 2,
      });
    }
  });

  it('leaves a plain quantity on the pack quantity next to a print quantity', () => {
    expect(guessMapping(['Name', 'Qty', 'Print Qty'])).toEqual({
      name: 0,
      packQty: 1,
      copies: 2,
    });
    expect(guessMapping(['الاسم', 'الكمية', 'عدد النسخ'])).toEqual({
      name: 0,
      packQty: 1,
      copies: 2,
    });
  });

  it('reads whole copy counts, including Arabic digits', () => {
    const parsed = parseCsvText(
      'Name,Price,Facings\nMilk,38.50,6\nSaffron,210,\nRice,90,٣\nOil,120,12.0',
    );
    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products.map((product) => product.copies)).toEqual([6, undefined, 3, 12]);
    expect(result.products[1]).not.toHaveProperty('copies');
  });

  it('flags counts that are not whole numbers from 1 to 999', () => {
    const parsed = parseCsvText('Name,Price,Copies\nA,1,0\nB,1,abc\nC,1,2.5\nD,1,1000\nE,1,-3');
    const result = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'EGP',
      idFactory(),
      undefined,
      parsed.rowNumbers,
    );
    expect(result.products).toHaveLength(5);
    expect(result.products.every((product) => !('copies' in product))).toBe(true);
    expect(result.issues.map((issue) => [issue.row, issue.field, issue.message])).toEqual([
      [2, 'copies', 'Print copies must be a whole number from 1 to 999, not "0"'],
      [3, 'copies', 'Print copies must be a whole number from 1 to 999, not "abc"'],
      [4, 'copies', 'Print copies must be a whole number from 1 to 999, not "2.5"'],
      [5, 'copies', 'Print copies must be a whole number from 1 to 999, not "1000"'],
      [6, 'copies', 'Print copies must be a whole number from 1 to 999, not "-3"'],
    ]);
  });

  it('writes copies to the export and reads them back', () => {
    const products: Product[] = [
      { id: 'a', name: 'Milk 1L', price: 3850, copies: 6 },
      { id: 'b', name: 'Saffron', price: 21000 },
    ];
    const csv = productsToCsv(products, 'EGP');
    const parsed = parseCsvText(csv);
    const column = parsed.headers.indexOf('copies');
    expect(column).toBeGreaterThan(-1);
    expect(parsed.rows.map((row) => row[column])).toEqual(['6', '']);

    const result = buildProducts(parsed.rows, guessMapping(parsed.headers), 'EGP', idFactory());
    expect(result.issues).toEqual([]);
    expect(result.products.map((product) => product.copies)).toEqual([6, undefined]);
  });
});

it('never stages partially parsed products with missing quotes', () => {
  const result = parseCsvText('SKU,Name\nA,"Apple\nB,Banana');
  expect(result.error).toBeTruthy();
  expect(result.headers).toEqual([]);
});

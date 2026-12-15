import { describe, expect, it } from 'vitest';
import JSZip from 'jszip';
import {
  columnFromRef,
  defaultSheet,
  excelSerialToIso,
  isDateNumberFormat,
  readXlsx,
  sheetToParsed,
  sheetsWithData,
  XlsxProblem,
} from './xlsxImport';
import { buildProducts, guessMapping } from './csvImport';
import { buildParsedProducts } from './importProducts';
import { ZipProblem } from './zipInspect';
import { XmlProblem } from './xmlScan';

/* ------------------------------------------------------- fixtures */

const NS = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const REL = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';

interface SheetFixture {
  name: string;
  /** Raw <row> markup. */
  rows: string;
  rightToLeft?: boolean | undefined;
  hidden?: boolean | undefined;
}

interface WorkbookFixture {
  sheets: SheetFixture[];
  shared?: string[] | undefined;
  date1904?: boolean | undefined;
  /** Extra numFmt codes, keyed by the cellXfs index that uses them. */
  styleFormats?: number[] | undefined;
  numFmts?: Array<{ id: number; code: string }> | undefined;
  extras?: Record<string, string> | undefined;
  omit?: string[] | undefined;
}

function sharedStringsXml(strings: readonly string[]): string {
  return (
    `<sst xmlns="${NS}" count="${strings.length}" uniqueCount="${strings.length}">` +
    strings.map((value) => `<si><t>${value}</t></si>`).join('') +
    '</sst>'
  );
}

function stylesXml(fixture: WorkbookFixture): string {
  const formats = fixture.styleFormats ?? [0];
  const numFmts = fixture.numFmts ?? [];
  return (
    `<styleSheet xmlns="${NS}">` +
    (numFmts.length > 0
      ? `<numFmts count="${numFmts.length}">${numFmts
          .map((entry) => `<numFmt numFmtId="${entry.id}" formatCode="${entry.code}"/>`)
          .join('')}</numFmts>`
      : '') +
    `<cellXfs count="${formats.length}">` +
    formats.map((id) => `<xf numFmtId="${id}" fontId="0" fillId="0" borderId="0"/>`).join('') +
    '</cellXfs></styleSheet>'
  );
}

async function makeXlsx(fixture: WorkbookFixture): Promise<ArrayBuffer> {
  const zip = new JSZip();
  const files: Record<string, string> = {
    '[Content_Types].xml': '<Types xmlns="x"/>',
    '_rels/.rels': `<Relationships xmlns="${REL}"><Relationship Id="rId1" Type="t" Target="xl/workbook.xml"/></Relationships>`,
    'xl/workbook.xml':
      `<workbook xmlns="${NS}" xmlns:r="${REL}">` +
      (fixture.date1904 ? '<workbookPr date1904="1"/>' : '') +
      '<sheets>' +
      fixture.sheets
        .map(
          (sheet, index) =>
            `<sheet name="${sheet.name}" sheetId="${index + 1}" r:id="rId${index + 1}"${
              sheet.hidden ? ' state="hidden"' : ''
            }/>`,
        )
        .join('') +
      '</sheets></workbook>',
    'xl/_rels/workbook.xml.rels':
      `<Relationships xmlns="${REL}">` +
      fixture.sheets
        .map(
          (_, index) =>
            `<Relationship Id="rId${index + 1}" Type="t" Target="worksheets/sheet${index + 1}.xml"/>`,
        )
        .join('') +
      '</Relationships>',
    'xl/styles.xml': stylesXml(fixture),
    'xl/sharedStrings.xml': sharedStringsXml(fixture.shared ?? []),
  };
  fixture.sheets.forEach((sheet, index) => {
    files[`xl/worksheets/sheet${index + 1}.xml`] =
      `<worksheet xmlns="${NS}"><sheetViews><sheetView workbookViewId="0"${
        sheet.rightToLeft ? ' rightToLeft="1"' : ''
      }/></sheetViews><sheetData>${sheet.rows}</sheetData></worksheet>`;
  });
  for (const [path, content] of Object.entries(fixture.extras ?? {})) {
    files[path] = content;
  }
  for (const path of fixture.omit ?? []) delete files[path];
  for (const [path, content] of Object.entries(files)) zip.file(path, content);
  const bytes = (await zip.generateAsync({ type: 'uint8array' })) as Uint8Array;
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
}

/** A row of shared-string cells, by their index in `shared`. */
function textRow(rowNumber: number, indexes: number[]): string {
  const cells = indexes
    .map(
      (index, column) =>
        `<c r="${String.fromCharCode(65 + column)}${rowNumber}" t="s"><v>${index}</v></c>`,
    )
    .join('');
  return `<row r="${rowNumber}">${cells}</row>`;
}

/* ---------------------------------------------------------- units */

describe('columnFromRef', () => {
  it('reads the column out of a cell reference', () => {
    expect(columnFromRef('A1')).toBe(0);
    expect(columnFromRef('Z9')).toBe(25);
    expect(columnFromRef('AA100')).toBe(26);
    expect(columnFromRef('BC12')).toBe(54);
    expect(columnFromRef('12')).toBe(-1);
  });
});

describe('excelSerialToIso', () => {
  it("uses the 1899-12-30 epoch above Excel's phantom leap day", () => {
    expect(excelSerialToIso(45000, false)?.date).toBe('2023-03-15');
    expect(excelSerialToIso(61, false)?.date).toBe('1900-03-01');
  });

  it('keeps the 1900 leap-year bug where the file put it', () => {
    // Serial 60 is 29 February 1900, a day that never existed.
    expect(excelSerialToIso(60, false)?.date).toBe('1900-02-29');
    expect(excelSerialToIso(59, false)?.date).toBe('1900-02-28');
    expect(excelSerialToIso(1, false)?.date).toBe('1900-01-01');
  });

  it('reads a 1904-mode workbook from its own epoch', () => {
    expect(excelSerialToIso(0, true)?.date).toBe('1904-01-01');
    expect(excelSerialToIso(43538, true)?.date).toBe('2023-03-15');
  });

  it('keeps the time of day when the serial carries one', () => {
    expect(excelSerialToIso(45000.5, false)).toEqual({
      date: '2023-03-15',
      time: '12:00:00',
    });
    expect(excelSerialToIso(-1, false)).toBeNull();
    expect(excelSerialToIso(Number.NaN, false)).toBeNull();
  });
});

describe('isDateNumberFormat', () => {
  it('knows the built-in date formats', () => {
    expect(isDateNumberFormat(14, undefined)).toBe(true);
    expect(isDateNumberFormat(22, undefined)).toBe(true);
    expect(isDateNumberFormat(0, undefined)).toBe(false);
    expect(isDateNumberFormat(4, undefined)).toBe(false);
  });

  it('reads a custom code, ignoring its literals', () => {
    expect(isDateNumberFormat(164, 'dd/mm/yyyy')).toBe(true);
    expect(isDateNumberFormat(165, '[$-409]d mmm yy')).toBe(true);
    expect(isDateNumberFormat(166, '0.00" m"')).toBe(false);
    expect(isDateNumberFormat(167, '#,##0.00')).toBe(false);
    expect(isDateNumberFormat(168, '"Total: "0.00')).toBe(false);
  });

  it('does not read the padding and fill characters of an accounting format as date letters', () => {
    expect(
      isDateNumberFormat(
        43,
        '_-* #,##0.00\\ _D_H_-;\\-* #,##0.00\\ _D_H_-;_-* "-"??\\ _D_H_-;_-@_-',
      ),
    ).toBe(false);
    expect(isDateNumberFormat(169, '_(* #,##0.00_);_(* \\(#,##0.00\\)')).toBe(false);
    expect(isDateNumberFormat(170, '#,##0.00_R_s')).toBe(false);
    expect(isDateNumberFormat(171, '*s0.00')).toBe(false);
    expect(isDateNumberFormat(172, 'dd_-mm_-yyyy')).toBe(true);
  });
});

/* -------------------------------------------------------- reading */

describe('readXlsx', () => {
  it('reads shared strings, numbers and booleans into a grid', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Price', 'Basmati Rice 5kg', 'أرز بسمتي'],
      sheets: [
        {
          name: 'Prices',
          rows:
            textRow(1, [0, 1]) +
            '<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>289.95</v></c></row>' +
            '<row r="3"><c r="A3" t="s"><v>3</v></c><c r="B3" t="b"><v>1</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets).toHaveLength(1);
    expect(workbook.sheets[0]!.rows).toEqual([
      ['Name', 'Price'],
      ['Basmati Rice 5kg', '289.95'],
      ['أرز بسمتي', 'TRUE'],
    ]);
    expect(workbook.sheets[0]!.rowNumbers).toEqual([1, 2, 3]);
  });

  it('reads inline strings and leaves formulas alone', async () => {
    const buffer = await makeXlsx({
      shared: [],
      sheets: [
        {
          name: 'Sheet1',
          rows:
            '<row r="1"><c r="A1" t="inlineStr"><is><t>Name</t></is></c>' +
            '<c r="B1" t="inlineStr"><is><t>Price</t></is></c></row>' +
            '<row r="2"><c r="A2" t="inlineStr"><is><r><t>Sun</t></r><r><t>flower Oil</t></r></is></c>' +
            '<c r="B2"><f>SUM(C2:D2)</f><v>164.99</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[1]).toEqual(['Sunflower Oil', '164.99']);
  });

  it('turns date-formatted serials into ISO dates', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Valid until'],
      styleFormats: [0, 14, 164],
      numFmts: [{ id: 164, code: 'dd/mm/yyyy' }],
      sheets: [
        {
          name: 'Offers',
          rows:
            textRow(1, [0, 1]) +
            '<row r="2"><c r="A2" t="s"><v>0</v></c><c r="B2" s="1"><v>45000</v></c></row>' +
            '<row r="3"><c r="A3" t="s"><v>1</v></c><c r="B3" s="2"><v>45001</v></c></row>' +
            // No date format, so the number stays a number.
            '<row r="4"><c r="A4" t="s"><v>0</v></c><c r="B4"><v>45000</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows.slice(1)).toEqual([
      ['Name', '2023-03-15'],
      ['Valid until', '2023-03-16'],
      ['Name', '45000'],
    ]);
  });

  it('gives percent and currency formatted numbers as their raw value', async () => {
    const buffer = await makeXlsx({
      shared: ['Margin'],
      styleFormats: [0, 9, 164],
      numFmts: [{ id: 164, code: '"£"#,##0.00' }],
      sheets: [
        {
          name: 'Sheet1',
          rows:
            textRow(1, [0]) +
            '<row r="2"><c r="A2" s="1"><v>0.15</v></c><c r="B2" s="2"><v>289.95</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[1]).toEqual(['0.15', '289.95']);
  });

  it('keeps the leading zeros a zero-padded format shows, so a UPC-A barcode stays whole', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Barcode', 'Zip', 'Tee'],
      styleFormats: [0, 164, 165],
      numFmts: [
        { id: 164, code: '000000000000' },
        { id: 165, code: '00000;-00000' },
      ],
      sheets: [
        {
          name: 'Sheet1',
          rows:
            textRow(1, [0, 1, 2]) +
            '<row r="2"><c r="A2" t="s"><v>3</v></c><c r="B2" s="1"><v>36000291452</v></c>' +
            '<c r="C2" s="2"><v>501</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[1]).toEqual(['Tee', '036000291452', '00501']);
    const parsed = sheetToParsed(workbook.sheets[0]!);
    const { products } = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'USD',
      () => 'p1',
      'en-US',
      parsed.rowNumbers,
      parsed.numeric,
    );
    expect(products[0]!.barcode).toBe('036000291452');
  });

  it('keeps 15 significant digits rather than the binary double', async () => {
    const buffer = await makeXlsx({
      shared: ['Price'],
      sheets: [
        {
          name: 'Sheet1',
          rows:
            textRow(1, [0]) +
            '<row r="2"><c r="A2"><v>1.2299999999999999822364316059975</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[1]).toEqual(['1.23']);
  });

  it("leaves a merged cell's neighbours empty and keeps the reference gaps", async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Price'],
      sheets: [
        {
          name: 'Sheet1',
          rows: '<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[0]).toEqual(['Name', '', 'Price']);
  });

  it('reads an error cell as its own text so the preview explains the row', async () => {
    const buffer = await makeXlsx({
      shared: ['Price'],
      sheets: [
        {
          name: 'Sheet1',
          rows: textRow(1, [0]) + '<row r="2"><c r="A2" t="e"><v>#N/A</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows[1]).toEqual(['#N/A']);
  });

  it("keeps an RTL sheet's cells in reference order and notes the direction", async () => {
    const buffer = await makeXlsx({
      shared: ['الاسم', 'السعر', 'أرز بسمتي'],
      sheets: [
        {
          name: 'قائمة الأسعار',
          rightToLeft: true,
          rows:
            textRow(1, [0, 1]) +
            '<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>289.95</v></c></row>',
        },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rightToLeft).toBe(true);
    expect(workbook.sheets[0]!.name).toBe('قائمة الأسعار');
    expect(workbook.sheets[0]!.rows[0]).toEqual(['الاسم', 'السعر']);
  });

  it('offers every sheet with data and skips hidden ones', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Rice', 'Oil'],
      sheets: [
        { name: 'Notes', rows: textRow(1, [0]) },
        { name: 'Grocery', rows: textRow(1, [0]) + textRow(2, [1]) },
        { name: 'Old', hidden: true, rows: textRow(1, [0]) + textRow(2, [2]) },
      ],
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets.map((sheet) => sheet.name)).toEqual(['Notes', 'Grocery']);
    expect(sheetsWithData(workbook).map((sheet) => sheet.name)).toEqual(['Grocery']);
    expect(defaultSheet(workbook).name).toBe('Grocery');
  });

  it('never follows an external link or an external relationship', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Rice'],
      sheets: [{ name: 'Sheet1', rows: textRow(1, [0]) + textRow(2, [1]) }],
      extras: {
        'xl/externalLinks/externalLink1.xml':
          '<externalLink><externalBook r:id="rId1"/></externalLink>',
        'xl/externalLinks/_rels/externalLink1.xml.rels': `<Relationships xmlns="${REL}"><Relationship Id="rId1" Target="https://example.invalid/book.xlsx" TargetMode="External"/></Relationships>`,
      },
    });
    const workbook = await readXlsx(buffer);
    expect(workbook.sheets[0]!.rows).toEqual([['Name'], ['Rice']]);
  });
});

/* -------------------------------------------------- hostile input */

describe('readXlsx refusals', () => {
  it('refuses a workbook carrying a DOCTYPE', async () => {
    const buffer = await makeXlsx({
      shared: ['Name'],
      sheets: [{ name: 'Sheet1', rows: textRow(1, [0]) }],
    });
    const zip = await JSZip.loadAsync(buffer);
    zip.file(
      'xl/worksheets/sheet1.xml',
      '<!DOCTYPE worksheet [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>' +
        `<worksheet xmlns="${NS}"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>&xxe;</t></is></c></row></sheetData></worksheet>`,
    );
    const bytes = (await zip.generateAsync({
      type: 'uint8array',
    })) as Uint8Array;
    await expect(
      readXlsx(
        bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer,
      ),
    ).rejects.toThrow(XmlProblem);
  });

  it('refuses a zip that is not a workbook', async () => {
    const zip = new JSZip();
    zip.file('photo.png', 'not really a png');
    const bytes = (await zip.generateAsync({
      type: 'uint8array',
    })) as Uint8Array;
    await expect(
      readXlsx(
        bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer,
      ),
    ).rejects.toThrow(/isn’t a workbook/);
  });

  it('refuses a file that is not a zip at all', async () => {
    const bytes = new TextEncoder().encode('name,price\nRice,10\n');
    await expect(readXlsx(bytes.buffer as ArrayBuffer)).rejects.toThrow(ZipProblem);
  });

  it('refuses a truncated workbook', async () => {
    const buffer = await makeXlsx({
      shared: ['Name'],
      sheets: [{ name: 'Sheet1', rows: textRow(1, [0]) }],
    });
    await expect(readXlsx(buffer.slice(0, Math.floor(buffer.byteLength / 2)))).rejects.toThrow(
      ZipProblem,
    );
  });

  it('refuses a sheet claiming a million rows before reading them', async () => {
    const buffer = await makeXlsx({
      shared: ['Name'],
      sheets: [
        {
          name: 'Huge',
          rows: textRow(1, [0]) + '<row r="1048576"><c r="A1048576" t="s"><v>0</v></c></row>',
        },
      ],
    });
    await expect(readXlsx(buffer)).rejects.toThrow(XlsxProblem);
    await expect(readXlsx(buffer)).rejects.toThrow(/more than 50,000 rows/);
  });

  it('refuses a file over the size cap without unpacking it', async () => {
    await expect(readXlsx(new ArrayBuffer(11 * 1024 * 1024))).rejects.toThrow(/over 10 MB/);
  });
});

/* ------------------------------------------------- into the steps */

describe('sheetToParsed', () => {
  it('makes the header/rows shape the mapping step works on', async () => {
    const buffer = await makeXlsx({
      shared: ['Name', 'Price', 'Rice', 'Oil'],
      sheets: [
        {
          name: 'Prices',
          rows:
            textRow(1, [0, 1]) +
            '<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>289.95</v></c></row>' +
            '<row r="4"><c r="A4" t="s"><v>3</v></c><c r="B4"><v>164.99</v></c></row>',
        },
      ],
    });
    const parsed = sheetToParsed((await readXlsx(buffer)).sheets[0]!);
    expect(parsed.headers).toEqual(['Name', 'Price']);
    expect(parsed.rows).toEqual([
      ['Rice', '289.95'],
      ['Oil', '164.99'],
    ]);
    // Row 3 was blank, so an issue on the last row still points at row 4.
    expect(parsed.rowNumbers).toEqual([2, 4]);
    expect(parsed.error).toBeNull();
  });

  it('drops a merged banner row above the header', async () => {
    const buffer = await makeXlsx({
      shared: ['SEPTEMBER PRICE LIST', 'Name', 'Price', 'Rice'],
      sheets: [
        {
          name: 'Prices',
          rows:
            textRow(1, [0]) +
            textRow(2, [1, 2]) +
            '<row r="3"><c r="A3" t="s"><v>3</v></c><c r="B3"><v>289.95</v></c></row>',
        },
      ],
    });
    const parsed = sheetToParsed((await readXlsx(buffer)).sheets[0]!);
    expect(parsed.headers).toEqual(['Name', 'Price']);
    expect(parsed.rows).toEqual([['Rice', '289.95']]);
  });

  it('marks number cells, but not text or dates, for the product builder', async () => {
    const buffer = await makeXlsx({
      shared: ['PRICE LIST', 'September', 'Name', 'Price', 'Qty', 'Until', 'Rice', '11.988'],
      styleFormats: [0, 14],
      sheets: [
        {
          name: 'Prices',
          rows:
            textRow(1, [0]) +
            textRow(2, [1]) +
            textRow(3, [2, 3, 4, 5]) +
            '<row r="4"><c r="A4" t="s"><v>6</v></c><c r="B4"><v>11.988</v></c>' +
            '<c r="C4"><v>1.125</v></c><c r="D4" s="1"><v>46296</v></c></row>' +
            '<row r="5"><c r="A5" t="s"><v>6</v></c><c r="B5" t="s"><v>7</v></c></row>',
        },
      ],
    });
    const parsed = sheetToParsed((await readXlsx(buffer)).sheets[0]!);
    expect(parsed.headers).toEqual(['Name', 'Price', 'Qty', 'Until']);
    expect(parsed.numeric).toEqual([new Set([1, 2]), new Set()]);

    const { products } = buildParsedProducts(
      parsed,
      guessMapping(parsed.headers),
      'EUR',
      () => 'p1',
      'de-DE',
    );
    expect(products[0]).toMatchObject({ price: 1199, packQty: 1.125, validUntil: '2026-10-01' });
    expect(products[1]!.price).toBe(1198800);
  });

  it("builds products a workbook's columns map to", async () => {
    const buffer = await makeXlsx({
      shared: [
        'Name',
        'Arabic Name',
        'Price',
        'Barcode',
        'Basmati Rice 5kg',
        'أرز بسمتي',
        '6221031234569',
      ],
      sheets: [
        {
          name: 'Prices',
          rows:
            textRow(1, [0, 1, 2, 3]) +
            '<row r="2"><c r="A2" t="s"><v>4</v></c><c r="B2" t="s"><v>5</v></c>' +
            '<c r="C2"><v>289.95</v></c><c r="D2" t="s"><v>6</v></c></row>',
        },
      ],
    });
    const parsed = sheetToParsed((await readXlsx(buffer)).sheets[0]!);
    const mapping = guessMapping(parsed.headers);
    const result = buildProducts(
      parsed.rows,
      mapping,
      'EGP',
      () => 'p1',
      'en-GB',
      parsed.rowNumbers,
    );
    expect(result.issues).toEqual([]);
    expect(result.products[0]).toMatchObject({
      name: 'Basmati Rice 5kg',
      nameAr: 'أرز بسمتي',
      price: 28995,
      barcode: '6221031234569',
    });
  });
});

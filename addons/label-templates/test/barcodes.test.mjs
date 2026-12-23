import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { ALL_TEMPLATES, barcode, defaultSize } from '../dist/index.js';
import {
  MIN_MODULE_MM,
  encodeBarcode,
  moduleWidthMm,
  suggestSymbology,
} from '../scripts/barcode.mjs';
import { sampleContext } from '../scripts/render.mjs';

const GTIN = new Set(['EAN13', 'EAN8', 'UPC', 'ITF14']);

/** Every barcode each theme draws at the default stock, with the sample value it prints. */
const DRAWN = ALL_TEMPLATES.flatMap((template) => {
  const { product } = sampleContext(template);
  return template.themes.flatMap((theme) =>
    template
      .build(defaultSize(template), theme)
      .elements.filter((element) => element.type === 'barcode')
      .map((element) => ({
        where: `${template.id}/${theme.id}/${element.id}`,
        element,
        value: (element.source === 'literal' ? element.literal : product[element.source]) ?? '',
      })),
  );
});

describe('the ported barcode encoder', () => {
  it('encodes the reference values PriceTag Studio tests with', () => {
    assert.equal(encodeBarcode('4006381333931', 'EAN13').bits.length, 95);
    assert.equal(encodeBarcode('400638133393', 'EAN13').text, '4006381333931');
    assert.match(encodeBarcode('5901234123457', 'EAN13').bits, /^101[01]{42}01010[01]{42}101$/);
    assert.equal(encodeBarcode('96385074', 'EAN8').bits.length, 67);
    assert.equal(encodeBarcode('036000291452', 'UPC').bits.length, 95);
    assert.equal(encodeBarcode('ABC123', 'CODE128').bits.length, 11 * 9 + 2);
    assert.equal(encodeBarcode('12345678', 'CODE128').bits.length, 11 * 7 + 2);
    assert.equal(encodeBarcode('AB123456', 'CODE128').bits.length, 11 * 9 + 2);
    assert.equal(encodeBarcode('AB-12', 'CODE39').text, 'AB-12');
    assert.match(encodeBarcode('ab-12', 'CODE39').bits, /^[01]+$/);
    assert.equal(encodeBarcode('10012345678902', 'ITF14').text, '10012345678902');
    assert.equal(encodeBarcode('1001234567890', 'ITF14').text, '10012345678902');
    assert.match(encodeBarcode('10012345678902', 'ITF14').bits, /^1010[01]+1101$/);
  });

  it('refuses the values the app refuses, with its reason', () => {
    assert.throws(() => encodeBarcode('4006381333930', 'EAN13'), /check digit is wrong/);
    assert.throws(() => encodeBarcode('9400111108997090209897', 'EAN13'), /12 or 13 digits/);
    assert.throws(() => encodeBarcode('40063813339XY', 'EAN13'), /digits only/);
    assert.throws(() => encodeBarcode('', 'EAN8'), /empty/);
    assert.throws(() => encodeBarcode('café', 'CODE128'), /printable ASCII/);
    assert.throws(() => encodeBarcode('', 'CODE39'), /empty/);
    assert.throws(() => encodeBarcode('AB_12', 'CODE39'), /not encodable/);
    assert.throws(() => encodeBarcode('10012345678900', 'ITF14'), /check digit is wrong/);
  });
});

describe('the barcode factory', () => {
  const frame = { xMm: 0, yMm: 0, wMm: 30, hMm: 10 };

  it('draws the product GTIN as EAN-13 unless told otherwise', () => {
    const element = barcode('barcode', frame);
    assert.equal(element.symbology, 'EAN13');
    assert.equal(element.color, '#111418');
    assert.equal(element.source, 'barcode');
  });

  it('takes a colour, or a symbology and colour as options', () => {
    assert.equal(barcode('barcode', frame, '#d92c2c').color, '#d92c2c');
    const tracking = barcode('barcode', frame, { symbology: 'CODE128' });
    assert.equal(tracking.symbology, 'CODE128');
    assert.equal(tracking.color, '#111418');
  });
});

describe('template barcodes', () => {
  it('draws at least one, so the checks below check something', () => {
    assert.ok(DRAWN.length > 0);
  });

  it('encodes every sample value with the symbology its barcode names', () => {
    const refused = [];
    for (const { where, element, value } of DRAWN) {
      try {
        encodeBarcode(value, element.symbology);
      } catch (error) {
        refused.push(`${where} (${element.symbology}): ${error.message}`);
      }
    }
    assert.deepEqual(refused, []);
  });

  it(`prints every module at least ${MIN_MODULE_MM} mm wide on the default stock`, () => {
    const narrow = DRAWN.filter(({ element, value }) => moduleWidthMm(element, value) < MIN_MODULE_MM)
      .map(({ where, element, value }) => `${where}: ${moduleWidthMm(element, value).toFixed(3)} mm`);
    assert.deepEqual([...new Set(narrow)], []);
  });

  // The app's preflight warns about a product barcode with a wrong check
  // digit, judged by the GTIN barcodes that print it or by its digit count.
  it('seeds sample barcodes with valid check digits, printed or not', () => {
    const wrong = [];
    for (const template of ALL_TEMPLATES) {
      const value = template.defaults?.product.barcode;
      if (value === undefined) continue;
      const suggested = suggestSymbology(value);
      const printed = DRAWN.filter(
        ({ where, element }) => where.startsWith(`${template.id}/`) && element.source === 'barcode',
      ).map(({ element }) => (GTIN.has(element.symbology) ? element.symbology : suggested));
      for (const symbology of new Set(printed.length ? printed : [suggested])) {
        if (!GTIN.has(symbology)) continue;
        try {
          encodeBarcode(value, symbology);
        } catch (error) {
          wrong.push(`${template.id} (${symbology}): ${error.message}`);
        }
      }
    }
    assert.deepEqual(wrong, []);
  });
});

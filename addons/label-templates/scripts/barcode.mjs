// PriceTag Studio's barcode encoder (Linear Pad, src/modules/sales/price-tags/lib/barcode.ts)
// ported for the symbologies the templates use, so the tests and the gallery
// accept exactly the values the app draws and refuse the ones it refuses.

const L_CODES = [
  '0001101',
  '0011001',
  '0010011',
  '0111101',
  '0100011',
  '0110001',
  '0101111',
  '0111011',
  '0110111',
  '0001011',
];
const R_CODES = L_CODES.map((code) => [...code].map((bit) => (bit === '0' ? '1' : '0')).join(''));
const G_CODES = R_CODES.map((code) => [...code].reverse().join(''));
const EAN13_PARITY = [
  'LLLLLL',
  'LLGLGG',
  'LLGGLG',
  'LLGGGL',
  'LGLLGG',
  'LGGLLG',
  'LGGGLL',
  'LGLGLG',
  'LGLGGL',
  'LGGLGL',
];

const CODE128_WIDTHS = [
  '212222', '222122', '222221', '121223', '121322', '131222', '122213', '122312', '132212',
  '221213', '221312', '231212', '112232', '122132', '122231', '113222', '123122', '123221',
  '223211', '221132', '221231', '213212', '223112', '312131', '311222', '321122', '321221',
  '312212', '322112', '322211', '212123', '212321', '232121', '111323', '131123', '131321',
  '112313', '132113', '132311', '211313', '231113', '231311', '112133', '112331', '132131',
  '113123', '113321', '133121', '313121', '211331', '231131', '213113', '213311', '213131',
  '311123', '311321', '331121', '312113', '312311', '332111', '314111', '221411', '431111',
  '111224', '111422', '121124', '121421', '141122', '141221', '112214', '112412', '122114',
  '122411', '142112', '142211', '241211', '221114', '413111', '241112', '134111', '111242',
  '121142', '121241', '114212', '124112', '124211', '411212', '421112', '421211', '212141',
  '214121', '412121', '111143', '111341', '131141', '114113', '114311', '411113', '411311',
  '113141', '114131', '311141', '411131', '211412', '211214', '211232', '2331112',
];
const CODE128_START_B = 104;
const CODE128_START_C = 105;
const CODE128_CODE_B = 100;
const CODE128_CODE_C = 99;
const CODE128_STOP = 106;

/** Light margins either side of the bars, in modules, as the app draws them. */
export const QUIET_ZONE = {
  EAN13: { left: 11, right: 7 },
  EAN8: { left: 7, right: 7 },
  UPC: { left: 9, right: 9 },
  CODE128: { left: 10, right: 10 },
};

/** GS1's smallest X-dimension for EAN/UPC at the point of sale (80% magnification). */
export const MIN_MODULE_MM = 0.264;

const GTIN = {
  EAN13: { name: 'EAN-13', dataLength: 12 },
  EAN8: { name: 'EAN-8', dataLength: 7 },
  UPC: { name: 'UPC-A', dataLength: 11 },
};

function checkDigit(data) {
  let sum = 0;
  for (let i = 0; i < data.length; i += 1) {
    sum += Number(data[data.length - 1 - i]) * (i % 2 === 0 ? 3 : 1);
  }
  return (10 - (sum % 10)) % 10;
}

function gtinDigits(value, { name, dataLength }) {
  const cleaned = value.replace(/[\s-]/g, '');
  if (cleaned === '') throw new Error(`${name} value is empty.`);
  if (!/^[0-9]+$/.test(cleaned)) throw new Error(`${name} accepts digits only: "${value}".`);
  if (cleaned.length === dataLength) return cleaned + checkDigit(cleaned);
  if (cleaned.length !== dataLength + 1) {
    throw new Error(
      `${name} needs ${dataLength} or ${dataLength + 1} digits, got ${cleaned.length} in "${value}".`,
    );
  }
  const expected = checkDigit(cleaned.slice(0, dataLength));
  if (expected !== Number(cleaned[dataLength])) {
    throw new Error(
      `${name} check digit is wrong in "${value}": expected ${expected}, got ${cleaned[dataLength]}.`,
    );
  }
  return cleaned;
}

function eanBits(digits13) {
  const parity = EAN13_PARITY[Number(digits13[0])];
  let bits = '101';
  for (let i = 1; i <= 6; i += 1) {
    bits += (parity[i - 1] === 'L' ? L_CODES : G_CODES)[Number(digits13[i])];
  }
  bits += '01010';
  for (let i = 7; i <= 12; i += 1) bits += R_CODES[Number(digits13[i])];
  return `${bits}101`;
}

function ean8Bits(digits8) {
  let bits = '101';
  for (let i = 0; i < 4; i += 1) bits += L_CODES[Number(digits8[i])];
  bits += '01010';
  for (let i = 4; i < 8; i += 1) bits += R_CODES[Number(digits8[i])];
  return `${bits}101`;
}

function digitRun(value, from) {
  let i = from;
  while (i < value.length && value[i] >= '0' && value[i] <= '9') i += 1;
  return i - from;
}

function code128Bits(value) {
  if (value === '') throw new Error('Code 128 value is empty.');
  for (const char of value) {
    const code = char.charCodeAt(0);
    if (code < 32 || code > 126) {
      throw new Error(`Code 128 supports printable ASCII only; "${char}" is not encodable.`);
    }
  }
  let setC = /^[0-9]+$/.test(value) && value.length % 2 === 0;
  const symbols = [setC ? CODE128_START_C : CODE128_START_B];
  let i = 0;
  while (i < value.length) {
    if (setC) {
      if (digitRun(value, i) >= 2) {
        symbols.push(Number(value.slice(i, i + 2)));
        i += 2;
      } else {
        symbols.push(CODE128_CODE_B);
        setC = false;
      }
    } else {
      const run = digitRun(value, i);
      if (run >= 4) {
        if (run % 2 === 1) {
          symbols.push(value.charCodeAt(i) - 32);
          i += 1;
        }
        symbols.push(CODE128_CODE_C);
        setC = true;
      } else {
        symbols.push(value.charCodeAt(i) - 32);
        i += 1;
      }
    }
  }
  const sum = symbols.reduce((total, symbol, pos) => total + symbol * (pos === 0 ? 1 : pos), 0);
  symbols.push(sum % 103, CODE128_STOP);
  let bits = '';
  for (const symbol of symbols) {
    [...CODE128_WIDTHS[symbol]].forEach((width, run) => {
      bits += (run % 2 === 0 ? '1' : '0').repeat(Number(width));
    });
  }
  return bits;
}

/**
 * The modules of `value` in `symbology` ('1' a bar, '0' a space) and the
 * digits printed under it. Throws, with the app's reason, on a value the app
 * would refuse to draw.
 */
export function encodeBarcode(value, symbology) {
  switch (symbology) {
    case 'EAN13': {
      const digits = gtinDigits(value, GTIN.EAN13);
      return { bits: eanBits(digits), text: digits };
    }
    case 'UPC': {
      const digits = gtinDigits(value, GTIN.UPC);
      return { bits: eanBits(`0${digits}`), text: digits };
    }
    case 'EAN8': {
      const digits = gtinDigits(value, GTIN.EAN8);
      return { bits: ean8Bits(digits), text: digits };
    }
    case 'CODE128':
      return { bits: code128Bits(value), text: value };
    default:
      throw new Error(`The template tools do not encode ${symbology} barcodes yet.`);
  }
}

/**
 * The symbology the app checks a product barcode against when no design
 * prints it: the GTIN its digit count suggests, Code 128 for anything else.
 */
export function suggestSymbology(value) {
  const cleaned = value.replace(/[\s-]/g, '');
  if (/^[0-9]+$/.test(cleaned)) {
    if (cleaned.length === 13) return 'EAN13';
    if (cleaned.length === 14) return 'ITF14';
    if (cleaned.length === 12 || cleaned.length === 11) return 'UPC';
    if (cleaned.length === 8 || cleaned.length === 7) return 'EAN8';
  }
  return 'CODE128';
}

/** The width of one module when `value` fills the element's frame. */
export function moduleWidthMm(element, value) {
  const { bits } = encodeBarcode(value, element.symbology);
  const quiet = element.quietZone ? QUIET_ZONE[element.symbology] : { left: 0, right: 0 };
  return element.frame.wMm / (bits.length + quiet.left + quiet.right);
}

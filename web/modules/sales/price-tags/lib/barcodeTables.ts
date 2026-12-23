import type { Symbology } from '../types';

export const L_CODES = [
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

export const R_CODES = L_CODES.map((code) =>
  code
    .split('')
    .map((bit) => (bit === '0' ? '1' : '0'))
    .join(''),
);

export const G_CODES = R_CODES.map((code) => code.split('').reverse().join(''));

export const EAN13_PARITY = [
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

export const CODE128_WIDTHS = [
  '212222',
  '222122',
  '222221',
  '121223',
  '121322',
  '131222',
  '122213',
  '122312',
  '132212',
  '221213',
  '221312',
  '231212',
  '112232',
  '122132',
  '122231',
  '113222',
  '123122',
  '123221',
  '223211',
  '221132',
  '221231',
  '213212',
  '223112',
  '312131',
  '311222',
  '321122',
  '321221',
  '312212',
  '322112',
  '322211',
  '212123',
  '212321',
  '232121',
  '111323',
  '131123',
  '131321',
  '112313',
  '132113',
  '132311',
  '211313',
  '231113',
  '231311',
  '112133',
  '112331',
  '132131',
  '113123',
  '113321',
  '133121',
  '313121',
  '211331',
  '231131',
  '213113',
  '213311',
  '213131',
  '311123',
  '311321',
  '331121',
  '312113',
  '312311',
  '332111',
  '314111',
  '221411',
  '431111',
  '111224',
  '111422',
  '121124',
  '121421',
  '141122',
  '141221',
  '112214',
  '112412',
  '122114',
  '122411',
  '142112',
  '142211',
  '241211',
  '221114',
  '413111',
  '241112',
  '134111',
  '111242',
  '121142',
  '121241',
  '114212',
  '124112',
  '124211',
  '411212',
  '421112',
  '421211',
  '212141',
  '214121',
  '412121',
  '111143',
  '111341',
  '131141',
  '114113',
  '114311',
  '411113',
  '411311',
  '113141',
  '114131',
  '311141',
  '411131',
  '211412',
  '211214',
  '211232',
  '2331112',
];

export const CODE128_START_B = 104;
export const CODE128_START_C = 105;
export const CODE128_CODE_B = 100;
export const CODE128_CODE_C = 99;
export const CODE128_STOP = 106;

export const CODE39_CHARS = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%';

export const CODE39_PATTERNS: Record<string, string> = {
  '0': '000110100',
  '1': '100100001',
  '2': '001100001',
  '3': '101100000',
  '4': '000110001',
  '5': '100110000',
  '6': '001110000',
  '7': '000100101',
  '8': '100100100',
  '9': '001100100',
  A: '100001001',
  B: '001001001',
  C: '101001000',
  D: '000011001',
  E: '100011000',
  F: '001011000',
  G: '000001101',
  H: '100001100',
  I: '001001100',
  J: '000011100',
  K: '100000011',
  L: '001000011',
  M: '101000010',
  N: '000010011',
  O: '100010010',
  P: '001010010',
  Q: '000000111',
  R: '100000110',
  S: '001000110',
  T: '000010110',
  U: '110000001',
  V: '011000001',
  W: '111000000',
  X: '010010001',
  Y: '110010000',
  Z: '011010000',
  '-': '010000101',
  '.': '110000100',
  ' ': '011000100',
  $: '010101000',
  '/': '010100010',
  '+': '010001010',
  '%': '000101010',
  '*': '010010100',
};

export const ITF_PATTERNS = [
  '00110',
  '10001',
  '01001',
  '11000',
  '00101',
  '10100',
  '01100',
  '00011',
  '10010',
  '01010',
];

export interface SymbologyLayout {
  /** Minimum light margins, in modules, either side of the bars. */
  quietLeft: number;
  quietRight: number;
  /** Bearer bar thickness above and below the bars, in modules. */
  bearer: number;
}

export const SYMBOLOGY_LAYOUT: Readonly<Record<Symbology, SymbologyLayout>> = {
  EAN13: { quietLeft: 11, quietRight: 7, bearer: 0 },
  EAN8: { quietLeft: 7, quietRight: 7, bearer: 0 },
  UPC: { quietLeft: 9, quietRight: 9, bearer: 0 },
  CODE128: { quietLeft: 10, quietRight: 10, bearer: 0 },
  CODE39: { quietLeft: 10, quietRight: 10, bearer: 0 },
  ITF14: { quietLeft: 10, quietRight: 10, bearer: 2 },
};

export const SYMBOLOGY_OPTIONS: ReadonlyArray<{
  id: Symbology;
  name: string;
  hint: string;
}> = [
  {
    id: 'EAN13',
    name: 'EAN-13',
    hint: '13-digit retail code used worldwide; enter 12 digits and the check digit is added.',
  },
  {
    id: 'EAN8',
    name: 'EAN-8',
    hint: '8-digit code for small packages; enter 7 digits and the check digit is added.',
  },
  {
    id: 'UPC',
    name: 'UPC-A',
    hint: '12-digit North American retail code; enter 11 digits and the check digit is added.',
  },
  {
    id: 'CODE128',
    name: 'Code 128',
    hint: 'Compact code for any text or numbers (SKUs, serials, internal codes).',
  },
  {
    id: 'CODE39',
    name: 'Code 39',
    hint: 'Simple code for uppercase letters and digits; wide but very tolerant.',
  },
  {
    id: 'ITF14',
    name: 'ITF-14',
    hint: '14-digit carton/case code; enter 13 digits and the check digit is added.',
  },
];

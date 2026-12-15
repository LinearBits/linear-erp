import type { UnitOfMeasure } from '../types';

const UNIT_ALIASES: Record<string, UnitOfMeasure> = {
  kilo: 'kg',
  kilogram: 'kg',
  kg: 'kg',
  كجم: 'kg',
  كيلو: 'kg',
  g: 'g',
  gram: 'g',
  gm: 'g',
  جم: 'g',
  جرام: 'g',
  l: 'l',
  lt: 'l',
  litre: 'l',
  liter: 'l',
  لتر: 'l',
  ml: 'ml',
  مل: 'ml',
  pc: 'pc',
  pcs: 'pc',
  piece: 'pc',
  ea: 'pc',
  each: 'pc',
  قطعة: 'pc',
  pack: 'pack',
  pk: 'pack',
  عبوة: 'pack',
  m: 'm',
  metre: 'm',
  meter: 'm',
  متر: 'm',
};

/** The unit an imported cell names, in any of the spellings price lists use. */
export function normalizeUnit(raw: string): UnitOfMeasure | undefined {
  const key = raw.trim().toLowerCase().replace(/\.+$/, '');
  return Object.hasOwn(UNIT_ALIASES, key) ? UNIT_ALIASES[key] : undefined;
}

import { describe, expect, it } from 'vitest';
import { formatMeasure, kgIn, lineQuantityLabel, measuredUnit, quantityWorth } from './measured';

const kg = measuredUnit('kg')!;

describe('measured units', () => {
  it('knows weight, volume, and length, however the catalog writes them', () => {
    expect(measuredUnit(' KG ')?.id).toBe('kg');
    expect(measuredUnit('كجم')?.id).toBe('kg');
    expect(measuredUnit('Units')).toBeNull();
    expect(measuredUnit('constructor')).toBeNull();
    expect(measuredUnit(undefined)).toBeNull();
  });

  it('says less than one in the small unit', () => {
    expect(formatMeasure(0.25, kg)).toBe('250 g');
    expect(formatMeasure(1.25, kg)).toBe('1.25 kg');
    expect(lineQuantityLabel({ quantity: 0.0625, unit: 'kg' })).toBe('62.5 g');
    expect(lineQuantityLabel({ quantity: 3 })).toBe('3');
  });

  it('puts a scale label’s kilograms in the unit the product is priced in', () => {
    expect(kgIn(kg, 0.35)).toBe(0.35);
    expect(kgIn(measuredUnit('g'), 0.35)).toBe(350);
    expect(kgIn(measuredUnit('lb'), 0.45359237)).toBe(1);
    expect(kgIn(null, 0.35)).toBe(0.35);
  });

  it('turns money into a weight, and gives nothing without a price', () => {
    expect(quantityWorth(100, 600)).toBe(0.167);
    expect(quantityWorth(100, 0)).toBe(0);
    expect(quantityWorth(100, undefined)).toBe(0);
  });
});

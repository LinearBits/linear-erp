import { describe, expect, it } from 'vitest';
import { isRecordLocked } from '@erp/kit/entity';
import catalog from './module';

/** Name and short form of each unit every company starts with: 002_erp_defaults.sql in the host. */
const SHIPPED_UNITS =
  'Unit=unit|Each=ea|Piece=pc|Set=set|Kilogram=kg|Meter=m|Liter=L|Square Meter=m²|Hour=hr|Box=box|' +
  'Case=case|Pallet=plt|Carton=ctn|Pack=pk|Bundle=bdl|Roll=roll|Sheet=sht|Bag=bag|Bottle=btl|Can=can|' +
  'Drum=drm|Dozen=doz|Gross=gr|Pair=pr|Gram=g|Milligram=mg|Metric Ton=t|Pound=lb|Ounce=oz|' +
  'Centimeter=cm|Millimeter=mm|Kilometer=km|Inch=in|Foot=ft|Yard=yd|Mile=mi|Milliliter=mL|' +
  'Centiliter=cL|Cubic Meter=m³|Gallon (US)=gal|Quart=qt|Pint=pt|Cup=cup|Fluid Ounce=fl oz|' +
  'Tablespoon=tbsp|Teaspoon=tsp|Square Foot=ft²|Minute=min|Day=day|Ream=rm';

describe('catalog module', () => {
  it('offers no unit that every company already has: the server refuses a second one', async () => {
    const units = catalog.entities?.find((s) => s.id === 'units');
    const shipped = SHIPPED_UNITS.toLowerCase().split('|');
    expect(shipped).toHaveLength(50);
    const taken = new Set(shipped.flatMap((unit) => unit.split('=')));
    const offered = [
      ...((await units?.loadPresets?.()) ?? []).map((preset) => preset.values),
      ...((await units?.loadStarterTemplates?.()) ?? []).map((starter) => starter.payload),
    ].flatMap((unit) => [String(unit.name).toLowerCase(), String(unit.abbreviation).toLowerCase()]);
    expect(offered.length).toBeGreaterThan(0);
    expect(offered.filter((text) => taken.has(text))).toEqual([]);
  });

  it('never fills a reorder level of zero into a variant: zero means “as the product”', async () => {
    const variants = catalog.entities?.find((s) => s.id === 'variants');
    const presets = (await variants?.loadPresets?.()) ?? [];
    expect(presets.length).toBeGreaterThan(0);
    const zeros = presets.filter((preset) =>
      ['reorder_level', 'reorder_quantity', 'min_stock_level'].some(
        (key) => preset.values[key] === 0,
      ),
    );
    expect(zeros.map((preset) => preset.id)).toEqual([]);
  });

  it('offers no edit of a unit the platform ships: the server writes only a company’s own units', () => {
    const units = catalog.entities?.find((s) => s.id === 'units');
    expect(units).toBeDefined();
    expect(isRecordLocked(units!, { id: 'kg', name: 'Kilogram', is_system: true })).toBe(true);
    expect(isRecordLocked(units!, { id: 'crate', name: 'Crate', is_system: false })).toBe(false);
  });

  it('sets who a product is bought from, how it is reordered and how it is tracked', () => {
    const keys = (id: string) =>
      catalog.entities?.find((s) => s.id === id)?.fields.map((f) => f.key);
    expect(keys('products')).toEqual(
      expect.arrayContaining([
        'supplier_id',
        'lead_time_days',
        'reorder_quantity',
        'max_stock_level',
        'track_serial_numbers',
        'track_batches',
        'allow_negative_stock',
      ]),
    );
    expect(keys('variants')).toEqual(
      expect.arrayContaining(['reorder_quantity', 'track_serial_numbers', 'track_batches']),
    );
  });
});

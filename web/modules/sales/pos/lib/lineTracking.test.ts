import { describe, expect, it } from 'vitest';
import { addToCart, replaceCartLine, type CartLine } from './cart';
import { cartUnits, parsePicks, tracksOf, withTracks } from './lineTracking';
import { parseParked } from './parked';
import { cartLineOf } from './saleLine';
import { scanMatchOf, serialOutText } from './scanner';

const PHONE = { id: 'phone', name: 'Phone', track_serial_numbers: true };
const line = (over: Partial<CartLine>): CartLine => ({
  key: 'k',
  productId: 'milk',
  name: 'Milk',
  quantity: 1,
  tax: null,
  ...over,
});
const batches = (...rows: [string, number][]) => ({
  serials: null,
  serialCount: 0,
  batches: rows.map(([batchNumber, quantity]) => ({ batchNumber, expiryDate: '', quantity })),
});

describe('a line whose units are tracked', () => {
  it('is known from the product or its variant, serial numbers first', () => {
    expect(tracksOf(PHONE, null)).toBe('serial');
    expect(tracksOf({ track_batches: true }, { track_serial_numbers: true })).toBe('serial');
    expect(tracksOf({ track_batches: true }, null)).toBe('batch');
    expect(tracksOf({}, {})).toBeUndefined();
  });

  it('gathers the serial numbers scanned one after another', () => {
    const scanned = (serial: string) => cartLineOf({ product: PHONE, variant: null, serial });
    const lines = addToCart(addToCart([], scanned('S1')), scanned('S2'));
    expect(lines).toMatchObject([
      { quantity: 2, tracks: 'serial', picks: { serials: ['S1', 'S2'] } },
    ]);
    expect(addToCart(lines, cartLineOf({ product: PHONE, variant: null }))[0]).toMatchObject({
      quantity: 3,
      picks: { serials: ['S1', 'S2'] },
    });
  });

  it('keeps every serial number when two lines become one', () => {
    const a = line({ key: 'a', tracks: 'serial', picks: { serials: ['S1'], batches: null } });
    const b = line({ key: 'b', tracks: 'serial', picks: { serials: ['S2'], batches: null } });
    expect(replaceCartLine([a, b], 'a', { ...a, key: 'b' })).toMatchObject([
      { key: 'b', quantity: 2, picks: { serials: ['S2', 'S1'] } },
    ]);
  });

  it('comes back from a parked order with its units', () => {
    const kept = line({ tracks: 'serial', picks: { serials: ['S1'], batches: null } });
    const raw = JSON.stringify([
      { id: 'c', registerId: 'r', lines: [kept, line({ key: 'm', tracks: 'batch' })] },
    ]);
    expect(parseParked(raw, 'r')[0]?.lines).toMatchObject([
      { tracks: 'serial', picks: { serials: ['S1'] } },
      { tracks: 'batch' },
    ]);
    expect(parsePicks({ serials: [1, ' '], batches: { A: '2', B: 3 } })).toEqual({
      serials: [],
      batches: { A: '2' },
    });
    expect(parsePicks('junk')).toBeUndefined();
  });

  it('is marked when the server knew it and the till did not', () => {
    expect(withTracks([line({}), line({ productId: 'pen' })], ['milk'], 'batch')).toMatchObject([
      { tracks: 'batch' },
      { productId: 'pen' },
    ]);
  });
});

describe('cartUnits', () => {
  it('fills batches earliest first and never offers one unit to two lines', () => {
    const units = cartUnits(
      [
        line({ key: 'a', tracks: 'batch', quantity: 3 }),
        line({ key: 'b', tracks: 'batch', quantity: 2 }),
        line({ key: 'c', tracks: 'batch', quantity: 4 }),
        line({ key: 'plain' }),
      ],
      () => batches(['M1', 4], ['M2', 3]),
    );
    expect(units.get('a')).toMatchObject({
      chosen: { batches: [{ batch_number: 'M1', quantity: 3 }] },
      error: null,
    });
    expect(units.get('b')?.chosen.batches).toEqual([
      { batch_number: 'M1', quantity: 1 },
      { batch_number: 'M2', quantity: 1 },
    ]);
    expect(units.get('c')?.error).toMatch(/must add up to 4; they add up to 2/);
    expect(units.has('plain')).toBe(false);
  });

  it('asks for each serial number, and refuses one that is gone or taken twice', () => {
    const options = () => ({ serials: ['S1', 'S2'], serialCount: 2, batches: null });
    const phone = (key: string, serials: string[] | null, quantity = 1) =>
      line({
        key,
        productId: 'phone',
        tracks: 'serial',
        quantity,
        picks: { serials, batches: null },
      });
    expect(cartUnits([phone('a', null)], options).get('a')?.error).toMatch(
      /Choose 1 serial number/,
    );
    expect(cartUnits([phone('a', ['S9'])], options).get('a')?.error).toMatch(
      /S9 is no longer in stock/,
    );
    const twice = cartUnits([phone('a', ['S1']), phone('b', ['S1'])], options);
    expect(twice.get('a')?.error).toBeNull();
    expect(twice.get('b')?.error).toMatch(/S1 is on this order twice/);
    expect(twice.get('b')?.options.serials).toEqual(['S2']);
    // Past the first page only the server knows, so it decides.
    const many = () => ({ serials: ['S1'], serialCount: 900, batches: null });
    expect(cartUnits([phone('a', ['S700'])], many).get('a')?.error).toBeNull();
  });

  it('leaves out a line whose options are not read yet', () => {
    expect(cartUnits([line({ tracks: 'batch' })], () => undefined).size).toBe(0);
  });
});

describe('scanning a serial number', () => {
  const match = (sublabel: string) => ({
    matches: [
      { entityType: 'serial', label: 'SN-7', sublabel, product_id: 'phone', variant_id: 'blue' },
      { entityType: 'customer', entityId: 'c', label: 'Mona' },
    ],
  });
  it('names the unit in stock, or says why it cannot be sold', () => {
    expect(scanMatchOf(match('available'), 'SN-7')).toEqual({
      kind: 'product',
      productId: 'phone',
      variantId: 'blue',
      serial: 'SN-7',
    });
    const out = scanMatchOf(match('sold'), 'SN-7');
    expect(out).toEqual({ kind: 'serial_out', serial: 'SN-7', status: 'sold' });
    expect(serialOutText({ serial: 'SN-7', status: 'sold' })).toBe(
      'Serial number SN-7 was already sold.',
    );
    expect(serialOutText({ serial: 'SN-7', status: 'odd' })).toMatch(/is not in stock/);
  });
});

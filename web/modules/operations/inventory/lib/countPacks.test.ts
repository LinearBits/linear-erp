import { describe, expect, it } from 'vitest';
import { enteredPackCounts, packCountEntry, packCountFields, scannedInto } from './countPacks';

const box = { name: 'Case', units: 12 };
const count = (packs: string, loose: string) => ({ unit: box, packs, loose });

describe('counting in packs', () => {
  it('adds the packs and the pieces outside them', () => {
    expect(packCountEntry(count('3', '5'))).toBe('41');
    expect(packCountEntry(count('', '5'))).toBe('5');
    expect(packCountEntry(count('0', ''))).toBe('0');
    expect(packCountEntry(count('', ''))).toBe('');
    expect(packCountEntry(count('x', '5'))).toBe('?');
  });

  it('counts a scan of the pack as one pack and of a piece as one piece', () => {
    expect(scannedInto(count('1', ''), box)).toEqual(count('2', ''));
    expect(scannedInto(count('1', '2'), null)).toEqual(count('1', '3'));
    expect(scannedInto(count('1', '2'), { name: 'Box', units: 6 })).toEqual(count('1', '8'));
  });

  it('sends the pack only for a line that counted some', () => {
    expect(packCountFields(count('3', '5'))).toEqual({
      unit_of_measure: 'Case',
      pack_quantity: 3,
      loose_quantity: 5,
    });
    expect(packCountFields(count('', '5'))).toEqual({});
    expect(packCountFields(undefined)).toEqual({});
  });

  it('drops the pack counts of lines that were cleared', () => {
    const counts = { a: count('1', ''), b: count('2', '') };
    expect(Object.keys(enteredPackCounts(counts, { a: '12', b: '' }))).toEqual(['a']);
  });
});

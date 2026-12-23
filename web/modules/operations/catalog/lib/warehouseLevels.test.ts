import { describe, expect, it } from 'vitest';
import { changedLevels, levelDrafts, levelOf, type LevelDraft } from './warehouseLevels';

const SHOPS = [
  { id: 'main', name: 'Main' },
  { id: 'north', name: 'North' },
];
const ROWS = [
  {
    id: '1',
    warehouse_id: 'main',
    reorder_level: '10.0000',
    max_stock_level: null,
    bin_location: 'A-3',
  },
  { id: '2', warehouse_id: 'main', product_variant_id: 'v1', reorder_level: 0, max_stock_level: 4 },
];
const typed = (entries: Record<string, Partial<LevelDraft>>) =>
  new Map(
    Object.entries(entries).map(([id, draft]) => [id, { reorder: '', max: '', bin: '', ...draft }]),
  );

describe('warehouse levels', () => {
  it('reads the product and each variant apart', () => {
    expect(levelOf(levelDrafts(ROWS, ''), 'main')).toEqual({ reorder: '10', max: '', bin: 'A-3' });
    expect(levelOf(levelDrafts(ROWS, 'v1'), 'main')).toEqual({ reorder: '0', max: '4', bin: '' });
    expect(levelOf(levelDrafts(ROWS, ''), 'north')).toEqual({ reorder: '', max: '', bin: '' });
  });

  it('sends only the warehouses that changed, an emptied one with nothing', () => {
    const saved = levelDrafts(ROWS, '');
    expect(changedLevels(SHOPS, saved, saved)).toEqual({ levels: [] });
    expect(
      changedLevels(SHOPS, saved, typed({ north: { reorder: '0', max: '5', bin: ' B ' } })),
    ).toEqual({
      levels: [
        { warehouse_id: 'main' },
        { warehouse_id: 'north', reorder_level: 0, max_stock_level: 5, bin_location: 'B' },
      ],
    });
  });

  it('names the warehouse and what is wrong with it', () => {
    const wrong = (draft: Partial<LevelDraft>) =>
      changedLevels(SHOPS, new Map(), typed({ north: draft }));
    expect(wrong({ reorder: '-1' })).toEqual({
      error: 'North: the reorder level must be zero or more.',
    });
    expect(wrong({ max: 'lots' })).toEqual({ error: 'North: the maximum must be zero or more.' });
    expect(wrong({ reorder: '9', max: '5' })).toEqual({
      error: 'North: the maximum must be at least the reorder level.',
    });
  });
});

import { describe, expect, it } from 'vitest';
import {
  addedTogether,
  draftEntry,
  isSendable,
  settle,
  sheetLine,
  shownEntries,
  shownPacks,
  unsavedCount,
  withNews,
  type Draft,
  type SheetLineData,
} from './countSession';

const READ = '2026-12-22T10:00:00Z';
const SEEN = '2026-12-22T09:30:00Z';
const line = (data: Partial<SheetLineData> = {}) => sheetLine({ product_id: 'p1', ...data }, READ);
const draft = (patch: Partial<Draft> = {}): Draft => ({
  raw: '4',
  at: '2026-12-22T10:05:00Z',
  seen: '',
  state: 'waiting',
  ...patch,
});
const counted: SheetLineData = {
  product_id: 'p1',
  expected: 5,
  counted_quantity: 7,
  counted_at: SEEN,
  counted_by: 'u2',
};

describe('a shared count sheet', () => {
  it('tells an uncounted line from one counted as none', () => {
    expect(line().stored).toBeNull();
    expect(line({ counted_quantity: 0, counted_at: SEEN }).stored).toMatchObject({ quantity: 0 });
    expect(shownEntries(new Map([['p1|', line({ counted_quantity: 0 })]]), new Map())).toEqual({
      'p1|': '0',
    });
  });

  it('shows what was typed over what is saved, and the packs it was counted in', () => {
    const stored = line({
      counted_quantity: 29,
      unit_of_measure: 'Case',
      units_per_pack: 12,
      pack_quantity: 2,
    });
    const lines = new Map([[stored.key, stored]]);
    expect(shownPacks(lines, new Map())).toEqual({
      'p1|': { unit: { name: 'Case', units: 12 }, packs: '2', loose: '5' },
    });
    const drafts = new Map([[stored.key, draft()]]);
    expect(shownEntries(lines, drafts)).toEqual({ 'p1|': '4' });
    expect(shownPacks(lines, drafts)).toEqual({});
  });

  it('sends when the shelf was counted and what was seen on the line', () => {
    expect(draftEntry(line({ product_variant_id: 'v1' }), draft({ seen: SEEN }))).toEqual({
      product_id: 'p1',
      product_variant_id: 'v1',
      counted_quantity: 4,
      counted_at: '2026-12-22T10:05:00Z',
      seen_counted_at: SEEN,
    });
    expect(draftEntry(line(), draft({ raw: '1', serials: ['S1'] }))).toMatchObject({
      serial_numbers: ['S1'],
    });
    // Blank makes the line uncounted again.
    expect(draftEntry(line(), draft({ raw: ' ', seen: SEEN }))).toEqual({
      product_id: 'p1',
      seen_counted_at: SEEN,
    });
    expect(isSendable(draft({ raw: 'x' }))).toBe(false);
    expect(isSendable(draft({ state: 'changed' }))).toBe(false);
  });

  it('keeps what was typed after a save was sent, building on what it saved', () => {
    const lines = new Map([['p1|', line()]]);
    const first = draft();
    const typedOn = draft({ raw: '45' });
    const answers = [{ product_id: 'p1', status: 'saved' as const, line: counted }];
    const sent = new Map([['p1|', first]]);

    const done = settle(lines, sent, sent, answers, READ);
    expect(done.drafts.size).toBe(0);
    expect(done.lines.get('p1|')?.stored?.quantity).toBe(7);

    const more = settle(lines, new Map([['p1|', typedOn]]), sent, answers, READ);
    expect(more.drafts.get('p1|')).toMatchObject({ raw: '45', seen: SEEN, state: 'waiting' });
  });

  it('asks about a line somebody else counted, and says why one was refused', () => {
    const lines = new Map([
      ['p1|', line()],
      ['p2|', sheetLine({ product_id: 'p2' }, READ)],
    ]);
    const drafts = new Map([
      ['p1|', draft()],
      ['p2|', draft()],
    ]);
    const next = settle(
      lines,
      drafts,
      drafts,
      [
        { product_id: 'p1', status: 'changed', line: counted },
        { product_id: 'p2', status: 'refused', message: 'Not kept in stock.' },
      ],
      READ,
    );
    expect(next.drafts.get('p1|')).toMatchObject({ raw: '4', state: 'changed' });
    expect(next.lines.get('p1|')?.stored).toMatchObject({ quantity: 7, by: 'u2' });
    expect(next.drafts.get('p2|')).toMatchObject({
      state: 'refused',
      message: 'Not kept in stock.',
    });
    expect(unsavedCount(next.drafts)).toEqual({ unsaved: 2, stuck: 2 });
  });

  it('takes a found item off the sheet once the server did', () => {
    const lines = new Map([['p1|', line({ added: true, counted_quantity: 2, counted_at: SEEN })]]);
    const sent = new Map([['p1|', draft({ raw: '' })]]);
    const next = settle(lines, sent, sent, [{ product_id: 'p1', status: 'saved' }], READ);
    expect(next.lines.size).toBe(0);
    expect(next.drafts.size).toBe(0);
  });

  it('takes over what others counted', () => {
    const lines = new Map([['p1|', line()]]);
    expect(withNews(lines, [], READ)).toBe(lines);
    const next = withNews(lines, [counted, { product_id: 'p9', added: true }], READ);
    expect(next.get('p1|')?.stored?.by).toBe('u2');
    expect(next.get('p9|')?.added).toBe(true);
  });

  it('adds two shelves of one item together', () => {
    expect(addedTogether(line(), draft())).toBeNull();
    expect(addedTogether(line(counted), draft())).toEqual({ raw: '11', seen: SEEN });

    const serial = line({ ...counted, tracks_serials: true, serial_numbers: ['S1', 'S2'] });
    expect(addedTogether(serial, draft({ raw: '2', serials: ['S2', 'S3'] }))).toMatchObject({
      raw: '3',
      serials: ['S1', 'S2', 'S3'],
    });

    const batch = line({
      ...counted,
      tracks_batches: true,
      batches: [{ batch_number: 'B1', quantity: 7, expiry_date: '2027-01-01' }],
    });
    expect(
      addedTogether(
        batch,
        draft({
          raw: '4',
          batches: [
            { batch_number: 'B1', quantity: 1 },
            { batch_number: 'B2', quantity: 3 },
          ],
        }),
      ),
    ).toMatchObject({
      raw: '11',
      batches: [
        { batch_number: 'B1', quantity: 8, expiry_date: '2027-01-01' },
        { batch_number: 'B2', quantity: 3 },
      ],
    });
  });
});

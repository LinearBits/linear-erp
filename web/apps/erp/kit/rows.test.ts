import { describe, expect, it } from 'vitest';
import {
  coerceFormValue,
  FieldValueError,
  formatFieldValue,
  inputValueOf,
  tableFields,
  type ErpEntityField,
  type ErpEntitySurface,
} from './entity';
import {
  blankRow,
  checkRows,
  parseRowsDraft,
  rowsDraftText,
  rowsFromValue,
  storedItems,
  type RowDraft,
} from './rows';

const tiers: ErpEntityField = {
  key: 'tiers',
  label: 'Spend tiers',
  type: 'json',
  rows: {
    noun: 'tier',
    fields: [
      { key: 'min_amount', label: 'Spend from', type: 'money', required: true },
      { key: 'percentage', label: 'Percent off', type: 'percent', required: true },
      { key: 'note', label: 'Note', type: 'text' },
    ],
    check: (row) => (Number(row['percentage']) > 100 ? 'At most 100% off.' : null),
  },
};

const tags: ErpEntityField = {
  key: 'tags',
  label: 'Tags',
  type: 'json',
  required: true,
  rows: {
    noun: 'tag',
    scalar: true,
    max: 2,
    fields: [{ key: 'tag', label: 'Tag', type: 'text', required: true }],
  },
};

const approvers: ErpEntityField = {
  key: 'stages',
  label: 'Stages',
  type: 'json',
  rows: {
    noun: 'stage',
    fields: [
      {
        key: 'kind',
        label: 'Kind',
        type: 'enum',
        required: true,
        options: [
          { value: 'role', label: 'Role' },
          { value: 'user', label: 'Person' },
        ],
      },
      {
        key: 'user_id',
        label: 'Person',
        type: 'ref',
        refEntity: 'User',
        required: true,
        when: (row) => row['kind'] === 'user',
      },
      { key: 'active', label: 'Active', type: 'boolean' },
    ],
  },
};

const edit = (rows: readonly RowDraft[], index: number, patch: RowDraft) =>
  rows.map((row, i) => (i === index ? { ...row, ...patch } : row));

describe('rows fields: stored value ↔ rows', () => {
  it('reads a stored array, its JSON text, and nothing else', () => {
    expect(storedItems([1, 2])).toEqual([1, 2]);
    expect(storedItems('[{"a":1}]')).toEqual([{ a: 1 }]);
    expect(storedItems('{"a":1}')).toEqual([]);
    expect(storedItems('[broken')).toEqual([]);
    expect(storedItems(null)).toEqual([]);
    expect(storedItems({ a: 1 })).toEqual([]);
  });

  it('turns stored objects into rows of typed text, keeping keys the rows do not show', () => {
    const rows = rowsFromValue(tiers, [
      { min_amount: 100, percentage: 5, legacy: 'x' },
      { min_amount: '250.5', percentage: '10' },
    ]);
    expect(rows).toEqual([
      { min_amount: '100', percentage: '5', note: '', legacy: 'x' },
      { min_amount: '250.5', percentage: '10', note: '' },
    ]);
    expect(checkRows(tiers, rows).value).toEqual([
      { min_amount: 100, percentage: 5, note: null, legacy: 'x' },
      { min_amount: 250.5, percentage: 10, note: null },
    ]);
  });

  it('puts a bare stored value in a scalar row’s field and saves the bare value back', () => {
    const rows = rowsFromValue(tags, ['Free delivery', 'Early access']);
    expect(rows).toEqual([{ tag: 'Free delivery' }, { tag: 'Early access' }]);
    expect(checkRows(tags, rows).value).toEqual(['Free delivery', 'Early access']);
  });

  it('keeps the form draft stable, so an untouched list is not a change', () => {
    const stored = [{ min_amount: 100, percentage: 5 }];
    const draft = inputValueOf(tiers, stored);
    expect(draft).toBe(rowsDraftText(tiers, stored));
    expect(parseRowsDraft(draft)).toEqual(rowsFromValue(tiers, stored));
    expect(inputValueOf(tiers, JSON.stringify(stored))).toBe(draft);
    expect(inputValueOf(tiers, null)).toBe('[]');
  });

  it('fills a new record from the field’s default, given as stored JSON', () => {
    const field: ErpEntityField = { ...tags, defaultValue: '["Welcome gift"]' };
    expect(parseRowsDraft(inputValueOf(field, undefined, true))).toEqual([{ tag: 'Welcome gift' }]);
    expect(parseRowsDraft(inputValueOf(field, undefined, false))).toEqual([]);
  });

  it('starts a new row from each sub-field’s default', () => {
    expect(blankRow(approvers.rows!)).toEqual({ kind: '', user_id: '', active: false });
  });
});

describe('rows fields: checks', () => {
  it('names the row and the field to fill in', () => {
    const rows = rowsFromValue(tiers, [{ min_amount: 100, percentage: 5 }, {}]);
    const check = checkRows(tiers, rows);
    expect(check.rows[0]).toBeNull();
    expect(check.rows[1]?.fields).toEqual({
      min_amount: 'Enter spend from.',
      percentage: 'Enter percent off.',
    });
    expect(check.message).toBe('Tier 2: enter spend from.');
    expect(check.value).toBeNull();
  });

  it('refuses text where a number goes', () => {
    const rows = edit(rowsFromValue(tiers, [{ min_amount: 1, percentage: 5 }]), 0, {
      percentage: 'ten',
    });
    expect(checkRows(tiers, rows).message).toBe('Tier 1: enter percent off as a number.');
  });

  it('runs the row’s own rule once its fields are filled in', () => {
    const rows = rowsFromValue(tiers, [{ min_amount: 1, percentage: 120 }]);
    const check = checkRows(tiers, rows);
    expect(check.rows[0]).toEqual({ fields: {}, row: 'At most 100% off.' });
    expect(check.message).toBe('Tier 1: at most 100% off.');
  });

  it('asks for at least one row when the field is required, and holds the maximum', () => {
    expect(checkRows(tags, []).message).toBe('Add at least one tag.');
    expect(checkRows(tags, rowsFromValue(tags, ['a', 'b', 'c'])).message).toBe(
      'Keep at most 2 tags.',
    );
  });

  it('says how to fix an empty one-field row', () => {
    expect(checkRows(tags, [{ tag: ' ' }]).message).toBe('Tag 1: fill this in or remove it.');
  });

  it('checks and saves a conditional field only while it is shown', () => {
    const asRole = [{ kind: 'role', user_id: '', active: true }];
    expect(checkRows(approvers, asRole).value).toEqual([{ kind: 'role', active: true }]);
    const asUser = edit(asRole, 0, { kind: 'user' });
    expect(checkRows(approvers, asUser).message).toBe('Stage 1: choose person.');
    expect(checkRows(approvers, edit(asUser, 0, { user_id: 'u-1' })).value).toEqual([
      { kind: 'user', user_id: 'u-1', active: true },
    ]);
    expect(checkRows(approvers, edit(asRole, 0, { kind: 'robot' })).message).toBe(
      'Stage 1: choose kind.',
    );
  });
});

describe('rows fields in entity forms and views', () => {
  it('coerces the draft to the stored list, or throws the first problem', () => {
    const draft = JSON.stringify([{ min_amount: '50', percentage: '2.5', note: ' hi ' }]);
    expect(coerceFormValue(tiers, draft)).toEqual([
      { min_amount: 50, percentage: 2.5, note: 'hi' },
    ]);
    expect(coerceFormValue(tiers, '[]')).toEqual([]);
    expect(() => coerceFormValue(tags, '[]')).toThrow(FieldValueError);
    expect(() => coerceFormValue(tags, '[]')).toThrow('Add at least one tag.');
  });

  it('shows the rows on one line and leaves them out of default columns', () => {
    const record = {
      tiers: [
        { min_amount: 100, percentage: 5 },
        { min_amount: 200, percentage: 10 },
      ],
    };
    expect(formatFieldValue(tiers, record, { fallbackCurrency: 'USD' })).toBe(
      `${formatFieldValue({ key: 'm', label: 'm', type: 'money' }, { m: 100 }, { fallbackCurrency: 'USD' })} · 5%; ${formatFieldValue({ key: 'm', label: 'm', type: 'money' }, { m: 200 }, { fallbackCurrency: 'USD' })} · 10%`,
    );
    expect(formatFieldValue(tags, { tags: [] })).toBe('');
    const surface = {
      id: 's',
      entity: 'S',
      title: 'S',
      noun: 'S',
      resource: 's',
      fields: [{ key: 'name', label: 'Name', type: 'text' }, tiers],
    } as ErpEntitySurface;
    expect(tableFields(surface).map((f) => f.key)).toEqual(['name']);
  });

  it('leaves a json field without row fields as JSON text', () => {
    const bare: ErpEntityField = {
      key: 'x',
      label: 'X',
      type: 'json',
      rows: { noun: 'x', fields: [] },
    };
    expect(coerceFormValue(bare, '[1]')).toEqual([1]);
    expect(inputValueOf(bare, [1])).toBe('[\n  1\n]');
  });
});

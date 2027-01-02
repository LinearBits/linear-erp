import { describe, expect, it } from 'vitest';
import { ANY_VALUE } from './conditions';
import type { DecisionTableDoc } from './model';
import {
  analyzeTable,
  parseTableCsv,
  rowMatchesQuery,
  tableToCsv,
  tableToMarkdown,
  withBulkDeleted,
  withBulkDuplicated,
  withCatchAllRow,
  withRowInsertedAfter,
  withRowsOrderedSpecificFirst,
} from './tableInsights';

const WORDS = {
  reads: [],
  answers: [],
  loose: false,
  hook: false,
  about: '',
  statusField: '',
  readByPath: new Map(),
  answerByPath: new Map(),
};

const DOC: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['total', 'tier'],
  outputs: ['approved', 'reason'],
  rules: [
    {
      id: 'r1',
      when: { total: { op: '>=', value: '5000' }, tier: ANY_VALUE },
      then: { approved: 'false', reason: 'over_limit' },
      description: 'Large order',
    },
    {
      id: 'r2',
      when: { total: ANY_VALUE, tier: ANY_VALUE },
      then: { approved: 'true', reason: '' },
    },
  ],
};

describe('tableInsights', () => {
  it('detects duplicates, shadowed rows, empty answers, and missing catch-all', () => {
    const messy: DecisionTableDoc = {
      ...DOC,
      rules: [
        DOC.rules[1]!, // catch-all first shadows everything below
        DOC.rules[0]!,
        { ...DOC.rules[0]!, id: 'r3', then: { approved: '', reason: '' } },
      ],
    };
    const info = analyzeTable(messy);
    expect(info.hasCatchAll).toBe(true);
    expect(info.missingCatchAll).toBe(false);
    expect(info.shadowedRowIds.has('r1')).toBe(true);
    expect(info.duplicateRowIds.has('r1')).toBe(true);
    expect(info.duplicateRowIds.has('r3')).toBe(true);
    expect(info.emptyAnswerRowIds.has('r3')).toBe(true);
    expect(info.specificityOutOfOrder).toBe(true);

    const noFallback: DecisionTableDoc = { ...DOC, rules: [DOC.rules[0]!] };
    expect(analyzeTable(noFallback).missingCatchAll).toBe(true);
    expect(analyzeTable(withCatchAllRow(noFallback)).hasCatchAll).toBe(true);
  });

  it('orders more specific rows above catch-all rows and inserts/bulk-edits cleanly', () => {
    const reversed: DecisionTableDoc = { ...DOC, rules: [DOC.rules[1]!, DOC.rules[0]!] };
    const tightened = withRowsOrderedSpecificFirst(reversed);
    expect(tightened.rules.map((r) => r.id)).toEqual(['r1', 'r2']);

    const inserted = withRowInsertedAfter(DOC, 0);
    expect(inserted.rules).toHaveLength(3);
    expect(inserted.rules[0]?.id).toBe('r1');
    expect(inserted.rules[2]?.id).toBe('r2');

    const duped = withBulkDuplicated(DOC, new Set(['r1']));
    expect(duped.rules).toHaveLength(3);
    expect(withBulkDeleted(duped, new Set(['r2'])).rules).toHaveLength(2);
  });

  it('round-trips CSV and formats Markdown + filters rows', () => {
    const csv = tableToCsv(DOC);
    const parsed = parseTableCsv(csv, DOC);
    expect(parsed.error).toBeNull();
    expect(parsed.rows).toHaveLength(2);
    expect(parsed.rows[0]?.when['total']).toEqual({ op: '>=', value: '5000' });
    expect(parsed.rows[0]?.then['reason']).toBe('over_limit');
    expect(parsed.rows[0]?.description).toBe('Large order');

    expect(tableToMarkdown(DOC, WORDS)).toContain('| # | Total | Tier |');
    expect(rowMatchesQuery(DOC, DOC.rules[0]!, WORDS, 'over_limit')).toBe(true);
    expect(rowMatchesQuery(DOC, DOC.rules[1]!, WORDS, 'over_limit')).toBe(false);
  });
});

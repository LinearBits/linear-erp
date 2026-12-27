import { describe, expect, it } from 'vitest';
import { gridToJdm, jdmToGrid } from './jdm';
import { evaluateDecisionTableLocally, formulaCells, unfinishedCondition } from './model';
import { DECISION_TABLE_STARTERS, STARTER_CATEGORIES } from './starters';
import { rowsInWords } from './tableInWords';

describe('ready decision tables', () => {
  it('has its own id, name and a known category each', () => {
    expect(DECISION_TABLE_STARTERS.length).toBeGreaterThanOrEqual(15);
    const ids = DECISION_TABLE_STARTERS.map((starter) => starter.id);
    expect(new Set(ids).size).toBe(ids.length);
    const categories = new Set(STARTER_CATEGORIES.map((category) => category.id));
    for (const starter of DECISION_TABLE_STARTERS) {
      expect(categories.has(starter.category)).toBe(true);
      expect(starter.description).not.toBe('');
    }
  });

  it.each(DECISION_TABLE_STARTERS)(
    '$name stores, matches its scenario and reads aloud',
    (starter) => {
      const { doc, sampleInput, name } = starter;
      expect(jdmToGrid(gridToJdm(doc, name))).toEqual({ doc });
      expect(unfinishedCondition(doc)).toBeNull();
      expect(formulaCells(doc)).toBe(0);
      expect(Object.keys(sampleInput).sort()).toEqual([...doc.inputs].sort());
      const result = evaluateDecisionTableLocally(doc, sampleInput);
      expect(result.matchedRowIds.length).toBeGreaterThan(0);
      for (const rule of doc.rules) {
        expect(doc.outputs.every((output) => (rule.then[output] ?? '') !== '')).toBe(true);
      }
      // A table that stops at the first match answers every case.
      if (doc.hitPolicy === 'first') {
        const last = doc.rules.at(-1);
        const open = doc.inputs.every((input) => last?.when[input]?.op === 'any');
        expect(open || ['approval-routing', 'return-restocking'].includes(starter.id)).toBe(true);
      }
      expect(rowsInWords(doc)).toHaveLength(doc.rules.length);
    },
  );

  it('reads a row as a sentence', () => {
    const [volume] = DECISION_TABLE_STARTERS;
    const words = rowsInWords(volume!.doc);
    expect(words[0]).toBe(
      'When amount is 1,000 or more and quantity is 20 or more: discount percent is 15, tier label is Wholesale.',
    );
    expect(words.at(-1)).toBe('In every other case: discount percent is 0, tier label is Base.');
    expect(
      rowsInWords({
        hitPolicy: 'first',
        inputs: ['topic', 'vip', 'note', 'total'],
        outputs: ['fee', 'gone'],
        rules: [
          {
            id: 'a',
            when: {
              topic: { op: 'in', value: 'rent, salaries' },
              vip: { op: '==', value: 'true' },
              note: { op: 'contains', value: 'late' },
              total: { op: 'expr', value: '> credit_limit' },
            },
            then: { fee: '= total * 0.02', gone: '' },
          },
          { id: 'b', when: {}, then: {} },
        ],
      }),
    ).toEqual([
      'When topic is rent or salaries and vip is yes and note contains late and total passes > credit_limit: fee is worked out as total * 0.02.',
      'In every other case: nothing is set.',
    ]);
  });
});

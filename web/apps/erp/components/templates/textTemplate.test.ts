import { describe, expect, it } from 'vitest';
import {
  blankProblem,
  lengthProblem,
  mergeTemplateText,
  nextBlank,
  unfilledBlanks,
} from './textTemplate';

const PARTS = [
  { key: 'subject', label: 'Subject', maxLength: 20 },
  { key: 'body', label: 'Message', multiline: true },
];

describe('template text', () => {
  it('names each blank once and says what to fill in', () => {
    expect(unfilledBlanks('Hi [[Name]], see [[Date]]', 'and [[Name]]')).toEqual(['Name', 'Date']);
    expect(blankProblem('Hi [[Name]]')).toBe('Fill in the blanks first: Name.');
    expect(blankProblem('- [ ] a task and a [link](https://example.com)')).toBeNull();
  });

  it('walks from blank to blank and starts again at the top', () => {
    const text = 'a [[one]] b [[two]]';
    expect(nextBlank(text, 0)).toEqual([2, 9]);
    expect(nextBlank(text, 9)).toEqual([12, 19]);
    expect(nextBlank(text, 19)).toEqual([2, 9]);
    expect(nextBlank('none', 0)).toBeNull();
  });

  it('keeps every typed word when a template is added', () => {
    const typed = { subject: 'Mine', body: 'First line' };
    const filled = { subject: 'Theirs', body: 'Second line' };
    expect(mergeTemplateText(PARTS, typed, filled, 'add')).toEqual({
      subject: 'Mine',
      body: 'First line\n\nSecond line',
    });
    expect(mergeTemplateText(PARTS, typed, filled, 'replace')).toEqual(filled);
    expect(mergeTemplateText(PARTS, { subject: ' ', body: '' }, filled, 'add')).toEqual(filled);
  });

  it('leaves a text that stands by itself when the template has no words for it', () => {
    const parts = PARTS.map((part) => ({ ...part, separate: true }));
    const typed = { subject: 'Mine', body: 'First line' };
    const filled = { subject: '', body: 'Second line' };
    expect(mergeTemplateText(parts, typed, filled, 'replace')).toEqual({
      subject: 'Mine',
      body: 'Second line',
    });
    expect(mergeTemplateText(PARTS, typed, filled, 'replace')).toEqual(filled);
  });

  it('says which text is too long', () => {
    expect(lengthProblem(PARTS, { subject: 'x'.repeat(23) })).toMatch(/^Subject would be 3 /);
    expect(lengthProblem(PARTS, { subject: 'short', body: 'y'.repeat(9000) })).toBeNull();
  });
});

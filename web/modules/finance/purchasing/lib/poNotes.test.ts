import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { PO_NOTE_CATEGORIES, PO_NOTE_LIBRARY } from './poNotes';
import { PO_NOTE_TEMPLATES } from './poPresets';

describe('purchase notes', () => {
  it('are full sentences that need nothing filled in', () => {
    expect(PO_NOTE_TEMPLATES.length).toBeGreaterThanOrEqual(12);
    expect(new Set(PO_NOTE_TEMPLATES.map((item) => item.id)).size).toBe(PO_NOTE_TEMPLATES.length);
    for (const { id, text } of PO_NOTE_TEMPLATES) {
      expect(text, id).toMatch(/^[A-Z].*\.$/);
      expect(text, id).not.toMatch(/\{\{|\u2014/);
      // Hours, heights and other limits are the company's own: `poNotes.ts` asks for them.
      expect(text.replace('30 minutes', ''), id).not.toMatch(/\d/);
    }
  });

  it('with blanks are complete and in a group', () => {
    const groups = new Set<string>(PO_NOTE_CATEGORIES.map((group) => group.id));
    expect(checkTemplatePack(PO_NOTE_LIBRARY)).toEqual([]);
    expect(PO_NOTE_LIBRARY.every((item) => groups.has(item.category ?? ''))).toBe(true);
  });
});

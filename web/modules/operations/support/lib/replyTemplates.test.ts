import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { REPLY_CATEGORIES, REPLY_LIMIT } from './replyParts';
import { REPLY_TEMPLATES } from './replyTemplates';

describe('saved replies', () => {
  it('are complete and ready to fill in', () => {
    expect(checkTemplatePack(REPLY_TEMPLATES)).toEqual([]);
    expect(REPLY_TEMPLATES.length).toBeGreaterThanOrEqual(16);
  });

  it('are all in a group and short enough to send', () => {
    const groups = new Set<string>(REPLY_CATEGORIES.map((group) => group.id));
    for (const template of REPLY_TEMPLATES) {
      expect(groups.has(template.category ?? ''), template.id).toBe(true);
      expect(template.payload.body.length, template.id).toBeLessThan(REPLY_LIMIT / 4);
    }
  });
});

import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { ARTICLE_CATEGORIES } from './articleParts';
import { ARTICLE_TEMPLATES } from './articleTemplates';
import { articleBlocks } from './articleText';

describe('article structures', () => {
  it('are complete, and ask only for what they describe', () => {
    expect(checkTemplatePack(ARTICLE_TEMPLATES, { openBlanks: true })).toEqual([]);
    expect(ARTICLE_TEMPLATES.length).toBeGreaterThanOrEqual(8);
  });

  it('read as headings and text in the article view', () => {
    const groups = new Set<string>(ARTICLE_CATEGORIES.map((group) => group.id));
    for (const template of ARTICLE_TEMPLATES) {
      expect(groups.has(template.category ?? ''), template.id).toBe(true);
      const kinds = new Set(articleBlocks(template.payload.content).map((block) => block.kind));
      expect(kinds.has('heading'), template.id).toBe(true);
      expect(kinds.has('paragraph'), template.id).toBe(true);
    }
  });
});

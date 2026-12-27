import { GUIDE_ARTICLES } from './articleGuides';
import type { ArticleTemplate } from './articleParts';
import { RULE_ARTICLES } from './articleRules';
import { TEAM_ARTICLES } from './articleTeam';

/**
 * Starting structures. What is asked in the form is what several lines share;
 * the rest stays in the text as `[[a blank]]`, which the editor steps through.
 * Loaded with the article editor only: a `module.ts` never imports it.
 */
export const ARTICLE_TEMPLATES: readonly ArticleTemplate[] = [
  ...GUIDE_ARTICLES,
  ...RULE_ARTICLES,
  ...TEAM_ARTICLES,
];

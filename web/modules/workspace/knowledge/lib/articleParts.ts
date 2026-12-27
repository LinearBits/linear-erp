import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

export type ArticlePayload = {
  readonly title: string;
  readonly category: string;
  readonly content: string;
};

export const ARTICLE_PARTS = [
  { key: 'title', label: 'Title', maxLength: 200, placeholder: 'How to {{task}}' },
  { key: 'category', label: 'Category', maxLength: 80, optional: true, placeholder: 'How-to' },
  {
    key: 'content',
    label: 'Article text',
    multiline: true,
    placeholder: '## Before you start\n\n- {{what you need}}',
  },
] as const;

export const ARTICLE_CATEGORIES = [
  { id: 'guide', label: 'Guides' },
  { id: 'rules', label: 'Rules and processes' },
  { id: 'team', label: 'Team and training' },
  { id: 'news', label: 'Meetings and news' },
] as const;

export const day = (key: string, label: string, defaultValue: string): TemplateVariable => ({
  key,
  label,
  type: 'date',
  defaultValue,
});
export const company: TemplateVariable = {
  key: 'company',
  label: 'Company',
  placeholder: 'Nile Home Store',
};
export const owner: TemplateVariable = {
  key: 'owner',
  label: 'Who looks after this article',
  placeholder: 'Store manager',
  sources: ['owner', 'sender'],
};
export const reviewDay = day('review_on', 'Check it again on', '@today+6m');

export const ARTICLE_VARIABLES: readonly TemplateVariable[] = [
  company,
  owner,
  day('today', 'Today', '@today'),
  reviewDay,
];

export const KEPT_BY =
  '---\n\nKept up to date by {{owner}}. Next check: {{review_on | date:"month"}}.';

export type ArticleTemplate = TemplateDefinition<ArticlePayload>;

import { foldArabic } from '../lib/arabicText';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';

type SearchableTemplate = Pick<
  LabelTemplate,
  'id' | 'name' | 'description' | 'bestFor' | 'tags' | 'rtl' | 'defaults'
> & {
  themes: readonly Pick<TemplateTheme, 'name'>[];
};

export function normalizeTemplateSearchText(value: string): string {
  return foldArabic(value).toLocaleLowerCase().replace(/\s+/gu, ' ').trim();
}

export function matchesTemplateQuery(template: SearchableTemplate, query: string): boolean {
  const tokens = normalizeTemplateSearchText(query).split(' ').filter(Boolean);
  if (tokens.length === 0) return true;

  const searchable = normalizeTemplateSearchText(
    [
      template.name,
      template.id.replace(/-/g, ' '),
      template.description,
      template.bestFor,
      ...template.tags,
      ...template.themes.map((theme) => theme.name),
      isArabicTemplate(template) ? 'arabic عربي' : '',
    ].join(' '),
  );

  return tokens.every((token) => searchable.includes(token));
}

export function isArabicTemplate(
  template: Pick<LabelTemplate, 'rtl' | 'tags' | 'defaults'>,
): boolean {
  return (
    template.rtl === true ||
    template.defaults?.locale.toLowerCase().startsWith('ar-') === true ||
    template.tags.some((tag) => normalizeTemplateSearchText(tag) === 'arabic')
  );
}

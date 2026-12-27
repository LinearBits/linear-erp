import type { CampaignTemplate } from './campaignTemplateParts';
import { NEWS_CAMPAIGNS } from './campaignTemplatesNews';
import { SELLING_CAMPAIGNS } from './campaignTemplatesSell';

export { CAMPAIGN_CATEGORIES, CAMPAIGN_PARTS, CAMPAIGN_VARIABLES } from './campaignTemplateParts';

export const CAMPAIGN_TEMPLATES: readonly CampaignTemplate[] = [
  ...SELLING_CAMPAIGNS,
  ...NEWS_CAMPAIGNS,
];

/** The message as the mail reads it: a list line starts with `- `, not with a bullet. */
export function campaignMessage(text: string): string {
  return text.replace(/^[ \t]*•[ \t]+/gm, '- ').trim();
}

/** What the draft is called in your own list: "Win back, December 2026". */
export function campaignName(title: string, now: Date = new Date()): string {
  const month = new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric' }).format(now);
  return `${title}, ${month}`.slice(0, 200);
}

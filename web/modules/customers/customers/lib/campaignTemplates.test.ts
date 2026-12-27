import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import {
  CAMPAIGN_CATEGORIES,
  CAMPAIGN_TEMPLATES,
  campaignMessage,
  campaignName,
} from './campaignTemplates';

describe('campaign templates', () => {
  it('are complete and ready to fill in', () => {
    expect(checkTemplatePack(CAMPAIGN_TEMPLATES)).toEqual([]);
    expect(CAMPAIGN_TEMPLATES.length).toBeGreaterThanOrEqual(14);
  });

  it('greet each reader by the name the server puts in', () => {
    for (const { id, payload } of CAMPAIGN_TEMPLATES) {
      expect(payload.message.startsWith('Hello {name},'), id).toBe(true);
      expect(Boolean(payload.button_label), id).toBe(Boolean(payload.button_url));
    }
  });

  it('are all in a group', () => {
    const groups = new Set<string>(CAMPAIGN_CATEGORIES.map((group) => group.id));
    for (const { id, category } of CAMPAIGN_TEMPLATES) {
      expect(groups.has(category ?? ''), id).toBe(true);
    }
  });

  it('writes lists with the mark the mail knows', () => {
    expect(campaignMessage('New:\n\n• One\n• Two\n')).toBe('New:\n\n- One\n- Two');
  });

  it('names the draft after its template and month', () => {
    expect(campaignName('Win back', new Date(2026, 11, 26))).toBe('Win back, December 2026');
  });
});

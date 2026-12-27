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

  it('ask for every fact: only a day to choose or a way to write starts filled in', () => {
    for (const { id, variables = [] } of CAMPAIGN_TEMPLATES) {
      for (const { key, type, defaultValue } of variables) {
        if (defaultValue === undefined || type === 'date') continue;
        expect(key, id).toBe('angle');
      }
    }
    const expiry = CAMPAIGN_TEMPLATES.find((item) => item.id === 'campaign-points')?.variables;
    expect(expiry?.find((item) => item.key === 'end_date')?.defaultValue).toBeUndefined();
  });

  it('say nothing about the shop that nobody entered', () => {
    const said = CAMPAIGN_TEMPLATES.map((item) => item.payload.message).join('\n');
    expect(said).not.toMatch(
      /at any time|reads every|A person reads|closes the day before|has no date yet|arrived this week|need to give your name/,
    );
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

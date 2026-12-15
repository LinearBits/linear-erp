import { describe, expect, it } from 'vitest';
import {
  concentrationNote,
  daysAgo,
  overdueLabel,
  profilePath,
  rhythmLabel,
  segmentCopy,
  type InsightSummary,
} from './insights';

const summary = (patch: Partial<InsightSummary>): InsightSummary => ({
  customers: 10,
  repeat: 6,
  spent: 1000,
  repeat_rate: 60,
  average_order: 50,
  top_fifth_share: 40,
  typical_gap_days: 30,
  at_risk_spent: 200,
  at_risk_customers: 2,
  segments: [],
  ...patch,
});

describe('customer insights copy', () => {
  it('names the segments and falls back to the stored id', () => {
    expect(segmentCopy('champions')).toMatchObject({ label: 'Champions', tone: 'good' });
    expect(segmentCopy('at_risk')).toMatchObject({ label: 'At risk', tone: 'bad' });
    expect(segmentCopy('a_future_segment')).toEqual({
      label: 'a_future_segment',
      hint: '',
      tone: 'muted',
    });
  });

  it('reads recency and rhythm in days', () => {
    expect(daysAgo(0)).toBe('today');
    expect(daysAgo(1)).toBe('1 day ago');
    expect(daysAgo(124)).toBe('124 days ago');
    expect(rhythmLabel(30.91)).toBe('every 31 days');
    expect(rhythmLabel(0.4)).toBe('every day');
  });

  it('says how late the next purchase is', () => {
    expect(overdueLabel({ overdue_ratio: 0.19, churn_risk: 'low' })).toBe('Within their usual gap');
    expect(overdueLabel({ overdue_ratio: 3.46, churn_risk: 'high' })).toBe('3.5× their usual gap');
    expect(overdueLabel({ overdue_ratio: 1.6, churn_risk: 'medium' })).toBe('1.6× their usual gap');
  });

  it('links a customer to their profile', () => {
    expect(profilePath('c 1')).toBe('/erp/customers/profile?id=c%201');
  });

  it('reads how concentrated the takings are', () => {
    expect(concentrationNote(summary({}))).toBe('Takings are spread across customers');
    expect(concentrationNote(summary({ top_fifth_share: 59.5 }))).toBe(
      'The best fifth brings more than half',
    );
    expect(concentrationNote(summary({ top_fifth_share: 85 }))).toBe(
      'A few customers carry the business',
    );
    expect(concentrationNote(summary({ customers: 0, top_fifth_share: 0 }))).toBe(
      'No purchases in this window',
    );
  });
});

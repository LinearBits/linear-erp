import { describe, expect, it } from 'vitest';
import { recommendedActions, segmentRules, ungrouped } from './audiences';

describe('customer audiences', () => {
  it('reads characteristics objects as rules', () => {
    expect(
      segmentRules({
        order_frequency: { min: 12 },
        avg_basket: { gte: 50, lt: 200 },
        channel: ['pos', 'web'],
        vip: true,
      }),
    ).toEqual([
      { label: 'Order frequency', value: 'at least 12' },
      { label: 'Avg basket', value: 'at least 50 and under 200' },
      { label: 'Channel', value: 'pos, web' },
      { label: 'Vip', value: 'Yes' },
    ]);
  });

  it('reads rule lists and JSON text', () => {
    expect(segmentRules('[{"field":"last_purchase_days","operator":"gt","value":90}]')).toEqual([
      { label: 'Last purchase days', value: 'more than 90' },
    ]);
    expect(segmentRules(['Bought twice'])).toEqual([{ label: '', value: 'Bought twice' }]);
    expect(segmentRules(null)).toEqual([]);
  });

  it('reads recommended actions', () => {
    expect(recommendedActions('["Send a win-back offer", {"action": "Call them"}]')).toEqual([
      'Send a win-back offer',
      'Call them',
    ]);
    expect(recommendedActions({ email: 'Monthly newsletter' })).toEqual(['Monthly newsletter']);
    expect(recommendedActions(undefined)).toEqual([]);
  });

  it('counts customers outside every group', () => {
    expect(ungrouped(100, [30, 20])).toBe(50);
    expect(ungrouped(10, [30])).toBe(0);
  });
});

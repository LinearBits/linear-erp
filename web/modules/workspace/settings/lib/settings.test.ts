import { describe, expect, it } from 'vitest';
import { countApps, groupApps, readAppCatalogue } from './apps';
import {
  RULE_GROUPS,
  changedRuleValues,
  currentRuleValues,
  parseRuleInput,
  ruleGroup,
  ruleInputText,
} from './storeRules';

const catalogue = {
  plugins: [
    { id: 'tips', title: 'Tips', description: 'Tips Plugin', enabled: false, shopRole: 'optional' },
    { id: 'sales', title: 'Sales', enabled: true, shopRole: 'essential' },
    { id: 'webhooks', title: 'Webhooks', enabled: true, shopRole: 'provider' },
    { id: 'payroll', title: 'Payroll', enabled: false, shopRole: 'optional', can_enable: false },
    { id: 'loyalty', title: 'Loyalty', enabled: true, core: false, catalogStatus: 'beta' },
    { id: 'future', title: 'Future', enabled: false, catalogStatus: 'planned' },
  ],
};

describe('app catalogue', () => {
  it('reads roles, plan limits, and drops planned apps that are off', () => {
    const apps = readAppCatalogue(catalogue);
    expect(apps.map((a) => a.id)).toEqual(['loyalty', 'payroll', 'sales', 'tips', 'webhooks']);
    expect(apps.find((a) => a.id === 'tips')?.description).toBe('');
    expect(apps.find((a) => a.id === 'loyalty')).toMatchObject({ role: 'optional', beta: true });
  });

  it('groups switchable, not-in-plan, and always-on apps, hiding providers', () => {
    const groups = groupApps(readAppCatalogue(catalogue));
    expect(groups.switchable.map((a) => a.id)).toEqual(['loyalty', 'tips']);
    expect(groups.notInPlan.map((a) => a.id)).toEqual(['payroll']);
    expect(groups.alwaysOn.map((a) => a.id)).toEqual(['sales']);
    expect(groupApps(readAppCatalogue(catalogue), 'loy').switchable.map((a) => a.id)).toEqual([
      'loyalty',
    ]);
  });

  it('counts the apps running and the ones still to switch on', () => {
    expect(countApps(groupApps(readAppCatalogue(catalogue)))).toEqual({ on: 2, available: 1 });
  });
});

describe('store rules', () => {
  const stock = ruleGroup('inventory');
  const reservation = stock.sections
    .flatMap((s) => s.rules)
    .find((r) => r.key === 'reservation_minutes')!;
  const approval = stock.sections
    .flatMap((s) => s.rules)
    .find((r) => r.key === 'adjustment_approval_qty')!;

  it('finds each category’s group', () => {
    for (const group of RULE_GROUPS) expect(ruleGroup(group.category)).toBe(group);
  });

  it('reads stored values in either JSON form, with defaults for unsaved keys', () => {
    const values = currentRuleValues(stock, [
      { setting_key: 'negative_stock', setting_value: 'false' },
      { setting_key: 'reservation_minutes', setting_value: 30 },
      { setting_key: 'weighted_barcode_prefix', setting_value: '"21"' },
    ]);
    expect(values['negative_stock']).toBe(false);
    expect(values['reservation_minutes']).toBe(30);
    expect(values['weighted_barcode_prefix']).toBe('21');
    expect(values['blind_counts']).toBe(false);
  });

  it('validates input against the backend bounds', () => {
    expect(parseRuleInput(reservation, '45')).toEqual({ value: 45 });
    expect(parseRuleInput(reservation, '0')).toHaveProperty('error');
    expect(parseRuleInput(reservation, '1.5')).toHaveProperty('error');
    expect(parseRuleInput(approval, '')).toEqual({ value: 0 });
    expect(ruleInputText(approval, 0)).toBe('');
  });

  it('saves only the keys that changed, as JSON text', () => {
    const saved = currentRuleValues(stock, []);
    expect(
      changedRuleValues(stock, saved, { ...saved, negative_stock: false, barcode_prefix: '99' }),
    ).toEqual([
      { key: 'negative_stock', value: 'false', data_type: 'boolean' },
      { key: 'barcode_prefix', value: '"99"', data_type: 'string' },
    ]);
  });
});

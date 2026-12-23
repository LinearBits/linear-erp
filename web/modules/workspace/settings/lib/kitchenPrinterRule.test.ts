import { describe, expect, it } from 'vitest';
import {
  changedRuleValues,
  currentRuleValues,
  parseRuleInput,
  ruleGroup,
  ruleInputText,
} from '../storeRules';
import { choosePrinter, printerChoice } from './kitchenPrinterRule';

const till = ruleGroup('pos');
const rules = till.sections.flatMap((s) => s.rules);
const grill = rules.find((r) => r.key === 'kitchen_printer_grill')!;

describe('the kitchen printer rule', () => {
  it('reads and shows none, the till’s printer, or a network address', () => {
    const saved = (value: unknown) =>
      currentRuleValues(till, [{ setting_key: grill.key, setting_value: value }])[grill.key];
    expect(saved('"192.168.1.60"')).toBe('192.168.1.60');
    expect(saved('192.168.1.60')).toBe('192.168.1.60');
    expect(saved('till')).toBe('till');
    expect(saved(undefined)).toBe('');
    for (const value of ['', 'till', '192.168.1.60:9101']) {
      expect(parseRuleInput(grill, ruleInputText(grill, value))).toEqual({ value });
    }
    expect(printerChoice(ruleInputText(grill, 'till'))).toEqual({ place: 'till', address: '' });
  });

  it('refuses a network printer with no address or one the server would refuse', () => {
    for (const address of ['', 'http://192.168.1.60', '192.168.1.60:80', 'grill printer']) {
      expect(parseRuleInput(grill, choosePrinter('network', address))).toHaveProperty('error');
    }
    expect(parseRuleInput(grill, choosePrinter('network', ' 192.168.1.60:9105 '))).toEqual({
      value: '192.168.1.60:9105',
    });
  });

  it('saves only what changed, as text', () => {
    const saved = currentRuleValues(till, []);
    expect(changedRuleValues(till, saved, { ...saved, [grill.key]: 'till' })).toEqual([
      { key: grill.key, value: '"till"', data_type: 'string' },
    ]);
  });

  it('adds no service charge and prints no ticket until the owner says so', () => {
    const defaults = currentRuleValues(till, []);
    expect(defaults).toMatchObject({ service_charge_pct: 0, kitchen_printer_kitchen: '' });
  });
});

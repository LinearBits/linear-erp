import { describe, expect, it } from 'vitest';
import { gatherGroups, spreadGroups } from './fieldGroups';

describe('fieldGroups', () => {
  it('names the fields a company made itself one by one, and stores them in their group', () => {
    const stored = {
      status: 'open',
      custom_fields: { region: 'Giza', gift: true },
      address: { city: 'Cairo' },
    };
    const named = {
      status: 'open',
      'custom_fields.region': 'Giza',
      'custom_fields.gift': true,
      address: { city: 'Cairo' },
    };
    expect(spreadGroups(stored, 'custom')).toEqual(named);
    expect(gatherGroups(named, 'custom')).toEqual(stored);
    expect(gatherGroups({ 'customer.tier': 'gold' }, 'custom')).toEqual({
      'customer.tier': 'gold',
    });
  });

  it('puts the facts of a rule where the rule reads them', () => {
    const facts = {
      total: 12,
      customer: { tier: 'gold', address: { city: 'Cairo' }, tags: ['new'], extra: {} },
    };
    const named = {
      total: 12,
      'customer.tier': 'gold',
      'customer.address.city': 'Cairo',
      'customer.tags': ['new'],
      'customer.extra': {},
    };
    expect(spreadGroups(facts, 'any')).toEqual(named);
    expect(gatherGroups(named, 'any')).toEqual(facts);
  });

  it('leaves names alone where a step takes no groups', () => {
    const filters = { 'custom_fields.region': 'Giza', status: { in: ['open'] } };
    expect(spreadGroups(filters, undefined)).toBe(filters);
    expect(gatherGroups(filters, undefined)).toBe(filters);
  });

  it('loses nothing when a name and its group are both set', () => {
    const whole = { 'customer.tier': 'gold', customer: '{{entity.customer}}' };
    expect(gatherGroups(whole, 'any')).toEqual(whole);
    const own = { 'custom_fields.region': 'Giza', custom_fields: '{{entity.custom_fields}}' };
    expect(gatherGroups(own, 'custom')).toEqual(own);
    const deep = { 'customer.address.city': 'Cairo', customer: '{{entity.customer}}' };
    expect(gatherGroups(deep, 'any')).toEqual(deep);
    const inner = { 'customer.address.city': 'Cairo', 'customer.address': '{{entity.address}}' };
    expect(gatherGroups(inner, 'any')).toEqual({
      'customer.address.city': 'Cairo',
      customer: { address: '{{entity.address}}' },
    });
    const given = { tier: 'gold', city: 'Cairo' };
    const both = { 'customer.name': 'Mona', customer: given, 'customer.city': 'Giza' };
    expect(gatherGroups(both, 'any')).toEqual({
      customer: { name: 'Mona', tier: 'gold', city: 'Giza' },
    });
    expect(given).toEqual({ tier: 'gold', city: 'Cairo' });
    expect(gatherGroups({ '': 1, '.a': 2, 'a.': 3 }, 'any')).toEqual({ '': 1, '.a': 2, 'a.': 3 });
  });
});

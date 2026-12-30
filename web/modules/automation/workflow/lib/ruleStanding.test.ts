import { describe, expect, it } from 'vitest';
import { readLogicCatalog } from './logicCatalog';
import {
  countRules,
  filterRules,
  isAsked,
  isOnlyExample,
  isSwitchedOff,
  ruleRuns,
  ruleRunsSentence,
  ruleWhen,
  standingChips,
} from './ruleStanding';

const rules = readLogicCatalog({
  entries: [
    {
      key: 'pricing.resolve',
      title: 'Pricing resolution',
      module: 'sales',
      source: 'company_override',
      published: true,
      hasUnpublishedChanges: true,
    },
    {
      key: 'sales.credit_check',
      title: 'Credit check',
      module: 'sales',
      source: 'company_override',
      published: false,
    },
    {
      key: 'pos.checkout.validate',
      title: 'Checkout',
      module: 'pos',
      source: 'tenant_override',
      published: true,
    },
    {
      key: 'hr.leave.policy',
      title: 'Leave policy',
      module: 'hr',
      source: 'platform_default',
      published: true,
      hook: { when: 'When somebody asks for leave' },
    },
    {
      key: 'record.salesorder.create',
      title: 'Large orders',
      module: 'sales',
      source: 'company_override',
      published: false,
      hook: { when: 'When a sales order is created' },
    },
    {
      key: 'action.sellMembership',
      title: 'Members only',
      module: 'memberships',
      source: 'company_override',
      published: true,
      hook: { when: 'Before a membership is sold' },
    },
  ],
});
const byKey = (key: string) => rules.find((r) => r.key === key)!;

describe('what runs for a rule', () => {
  it.each([
    ['pricing.resolve', 'own'],
    ['sales.credit_check', 'erp'],
    ['pos.checkout.validate', 'workspace'],
    ['hr.leave.policy', 'erp'],
    ['record.salesorder.create', 'nothing'],
    ['action.sellMembership', 'own'],
  ])('%s: %s', (key, runs) => {
    expect(ruleRuns(byKey(key))).toBe(runs);
  });

  it('says a draft of an ERP rule does not run, and an own rule that is off decides nothing', () => {
    expect(ruleRunsSentence(byKey('sales.credit_check'))).toContain('a draft until you publish it');
    expect(ruleRunsSentence(byKey('hr.leave.policy'))).toBe(
      'The standard version runs, the one that comes with the ERP.',
    );
    expect(ruleRunsSentence(byKey('record.salesorder.create'))).toContain('This rule is off');
  });

  it('does not say that an example runs', () => {
    const tips = {
      key: 'tips.guard_policy',
      published: true,
      hasUnpublishedChanges: false,
      example: true,
    };
    const comesWithTheErp = { ...tips, source: 'platform' } as const;
    expect(isOnlyExample(comesWithTheErp)).toBe(true);
    expect(ruleRunsSentence(comesWithTheErp)).toBe(
      'Nothing here decides yet. The standard version is an example to start from.',
    );
    expect(standingChips(comesWithTheErp)[0]?.label).toBe('Only an example');
    const draft = { ...tips, source: 'company', published: false } as const;
    expect(ruleRunsSentence(draft)).toBe(
      'Nothing here decides yet. Yours is a draft until you publish it.',
    );
    expect(standingChips(draft).map((chip) => chip.label)).toEqual([
      'Only an example',
      'Changes not published',
    ]);
    for (const source of ['company', 'tenant'] as const) {
      expect(isOnlyExample({ ...tips, source })).toBe(false);
    }
    expect(isOnlyExample({ ...comesWithTheErp, example: undefined })).toBe(false);
  });

  it('says when the switch of a rule keeps it from being asked, and when only the standard version', () => {
    const rule = { key: 'promotions.apply', hasUnpublishedChanges: false } as const;
    const standard = { ...rule, source: 'platform', published: true } as const;
    const own = { ...rule, source: 'company', published: true } as const;
    const draft = { ...rule, source: 'company', published: false } as const;
    const flag = 'promotion_rules';
    const off = { switch: { flag, on: false, set: true } };
    const nobodySetIt = { switch: { flag, on: false, set: false } };
    const on = { switch: { flag, on: true, set: true } };
    const first = (standing: Parameters<typeof standingChips>[0]) => standingChips(standing)[0];

    for (const version of [standard, own, draft]) {
      expect(isAsked({ ...version, ...off })).toBe(false);
      expect(isSwitchedOff({ ...version, ...off })).toBe(true);
      expect(first({ ...version, ...off })).toEqual({ label: 'Switched off', tone: 'warn' });
      expect(ruleRunsSentence({ ...version, ...off })).toBe(
        'This rule is switched off. The ERP decides without it.',
      );
      expect(isAsked({ ...version, ...on })).toBe(true);
      expect(isAsked(version)).toBe(true);
      expect(isSwitchedOff({ ...version, ...nobodySetIt })).toBe(false);
    }
    expect(isAsked({ ...own, ...nobodySetIt })).toBe(true);
    expect(first({ ...own, ...nobodySetIt })?.label).toBe('Your version');
    for (const version of [standard, draft]) {
      expect(isAsked({ ...version, ...nobodySetIt })).toBe(false);
      expect(first({ ...version, ...nobodySetIt })?.label).toBe('Not asked');
      expect(ruleRunsSentence({ ...version, ...nobodySetIt })).toBe(
        'The ERP does not ask the standard version. It asks yours once you publish one.',
      );
    }
  });

  it('says at a glance whether a rule decides, whose it is and what waits', () => {
    const labels = (key: string, more?: Parameters<typeof standingChips>[1]) =>
      standingChips(byKey(key), more).map((chip) => chip.label);
    expect(labels('pricing.resolve')).toEqual(['Your version', 'Changes not published']);
    expect(labels('sales.credit_check')).toEqual(['Standard version', 'Changes not published']);
    expect(labels('sales.credit_check', { waiting: true })).toEqual([
      'Standard version',
      'Waits for approval',
    ]);
    expect(labels('action.sellMembership')).toEqual(['On']);
    expect(labels('record.salesorder.create')).toEqual(['Off']);
  });

  it('says when each rule is asked', () => {
    expect(ruleWhen(byKey('record.salesorder.create'))).toBe('When a sales order is created');
    expect(ruleWhen(byKey('hr.leave.policy'))).toBe('When somebody asks for leave');
    expect(ruleWhen({ key: 'custom.shipping' })).toBe('When a workflow asks it');
    expect(ruleWhen({ key: 'new.rule' })).toBe('');
  });
});

describe('finding rules', () => {
  const keys = (list: ReturnType<typeof filterRules>) => list.map((r) => r.key);

  it('counts and lists the company’s own, the ERP’s and the ones not published', () => {
    expect(countRules(rules, '')).toBe(6);
    expect(countRules(rules, 'own')).toBe(4);
    expect(keys(filterRules(rules, 'erp', ''))).toEqual([
      'pos.checkout.validate',
      'hr.leave.policy',
    ]);
    expect(keys(filterRules(rules, 'draft', ''))).toEqual([
      'pricing.resolve',
      'sales.credit_check',
      'record.salesorder.create',
    ]);
  });

  it('finds a rule by its moment, its app and its key, in any order of words', () => {
    expect(keys(filterRules(rules, '', 'created order'))).toEqual(['record.salesorder.create']);
    expect(
      keys(filterRules(rules, '', 'point of sale', (m) => (m === 'pos' ? 'Point of sale' : m))),
    ).toEqual(['pos.checkout.validate']);
    expect(keys(filterRules(rules, '', 'CREDIT_check'))).toEqual(['sales.credit_check']);
  });

  it('finds rules by tags and input or output fields', () => {
    const rule = {
      ...byKey('sales.credit_check'),
      tags: ['Crédit'],
      inputs: ['customer_balance'],
      outputs: ['allowed'],
    };
    expect(filterRules([rule], '', 'credit balance allowed')).toEqual([rule]);
  });
});

import { runInNewContext } from 'node:vm';
import { describe, expect, it } from 'vitest';
import { EMPTY_DRAFT, hasOwnEdits, withTemplate } from './functions';
import {
  DEFAULT_PAYLOAD,
  isReadyPayload,
  settingProblem,
  STARTER_TEMPLATES,
  starterBody,
  withSettings,
  type StarterTemplate,
} from './templates';
import { STARTER_CATEGORIES, type StarterSetting } from './starterTypes';

/** Runs code as the server does: a function body with the input as `json`, no other globals. */
function run(body: string, input: unknown): unknown {
  const script = `JSON.stringify((function (json) {${body}
;if (typeof handle === "function") { return handle(json); }
})(${JSON.stringify(input)}))`;
  return JSON.parse(String(runInNewContext(script, {}, { timeout: 1000 })));
}

const starter = (name: string): StarterTemplate => {
  const found = STARTER_TEMPLATES.find((item) => item.name === name);
  if (!found) throw new Error(`no starter ${name}`);
  return found;
};

describe.each(STARTER_TEMPLATES.map((item) => [item.name, item] as const))('%s', (_, item) => {
  it('gives the result it promises for its sample', () => {
    expect(run(item.body, JSON.parse(item.sample))).toEqual(JSON.parse(item.result));
  });

  it('survives an empty input', () => {
    expect(run(item.body, {})).toBeTypeOf('object');
  });

  it('says what it does and starts from answers that pass', () => {
    expect(item.name).toMatch(/^[a-z][a-z0-9-]+$/);
    expect(item.description).toMatch(/\.$/);
    expect(item.steps.length).toBeGreaterThan(1);
    expect(STARTER_CATEGORIES.map((category) => category.id)).toContain(item.category);
    for (const setting of item.settings) {
      expect(settingProblem(setting, setting.defaultValue)).toBeNull();
      expect(item.handler).toContain(`settings.${setting.property}`);
    }
  });

  it('reaches for nothing outside its input', () => {
    expect(item.body).not.toMatch(
      /\b(fetch|XMLHttpRequest|require|import|process|globalThis|eval|Function|setTimeout)\b/,
    );
    expect(item.body).not.toMatch(/https?:|api[_-]?key|secret|token|password/i);
  });
});

describe('starter settings', () => {
  it('has a name of its own for every starter and setting', () => {
    expect(new Set(STARTER_TEMPLATES.map((item) => item.name)).size).toBe(STARTER_TEMPLATES.length);
    for (const item of STARTER_TEMPLATES) {
      expect(new Set(item.settings.map((setting) => setting.key)).size).toBe(item.settings.length);
    }
  });

  it('puts the answers in the code, which then works with them', () => {
    const filled = withSettings(starter('delivery-fee'), { free_from: '50', basic_fee: '1,200' });
    expect(filled.body).toContain('freeFrom: 50,');
    expect(filled.body).toContain('basicFee: 1200,');
    expect(run(filled.body, { order_total: 60, weight_kg: 4 })).toMatchObject({
      fee: 0,
      free: true,
    });
  });

  it('never lets an answer become code', () => {
    const attack = '"}; while (true) {} //\n';
    const item = starter('low-stock-message');
    const body = starterBody(item, { greeting: attack, most_lines: '1); throw 1; (' });
    const sample = JSON.parse(item.sample) as unknown;
    expect(run(body, sample)).toEqual({
      count: 2,
      message: `${attack.trim()}\n- Black toner: 0 left\n- Printer paper: 4 left`,
    });
  });

  it('names what is wrong with an answer', () => {
    const base = { key: 'k', property: 'k', label: 'Limit', defaultValue: '1' } as const;
    const check = (setting: Partial<StarterSetting>, value: string) =>
      settingProblem({ ...base, type: 'number', ...setting }, value);
    expect(check({}, ' ')).toBe('Fill in “Limit”.');
    expect(check({}, 'ten')).toMatch(/Enter a number/);
    expect(check({}, '-1')).toBe('Enter 0 or more.');
    expect(check({ type: 'percent' }, '101')).toBe('Enter 100 or less.');
    expect(check({ type: 'time' }, '9am')).toMatch(/24-hour/);
    expect(check({ type: 'choice', options: [{ value: 'a' }] }, 'b')).toMatch(/Choose/);
    expect(check({ type: 'money' }, '1,250.50')).toBeNull();
  });

  it('keeps a spreadsheet from reading exported text as a formula', () => {
    const { csv } = run(starter('order-lines-csv').body, {
      items: [{ sku: '=1+1', name: 'A "b"', quantity: 1, price: -2 }],
    }) as { csv: string };
    expect(csv.split('\r\n')[1]).toBe(`'=1+1,"A ""b""",1,-2`);
  });
});

describe('leaving a starter', () => {
  it('loses nothing as it came, and asks once its settings were changed', () => {
    const item = starter('loyalty-points');
    expect(hasOwnEdits(withTemplate(EMPTY_DRAFT, item), EMPTY_DRAFT)).toBe(false);
    const own = withSettings(item, { points_per_unit: '5' });
    expect(hasOwnEdits(withTemplate(EMPTY_DRAFT, own), EMPTY_DRAFT)).toBe(true);
  });

  it('tells a ready payload from one the person typed', () => {
    expect(isReadyPayload('')).toBe(true);
    expect(isReadyPayload(DEFAULT_PAYLOAD)).toBe(true);
    expect(isReadyPayload(starter('loyalty-points').sample)).toBe(true);
    expect(isReadyPayload('{ "amount": 3 }')).toBe(false);
  });
});

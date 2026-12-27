import { readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { isOnlyExample, ruleWhen } from './ruleStanding';

const CATALOG = resolve(
  __dirname,
  '../../../../../backend/internal/modules/workflow/logic/catalog',
);
const ENTRY = /Key:\s+"([^"]+)",\s+Title:\s+"[^"]+",\s+Description:\s+"((?:[^"\\]|\\.)*)"/g;

/** The rules that come with the ERP, as the server lists them. */
const rules = readdirSync(CATALOG)
  .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  .flatMap((file) => [...readFileSync(resolve(CATALOG, file), 'utf8').matchAll(ENTRY)])
  .map(([, key = '', description = '']) => ({ key, description }));

describe('the rules the server comes with', () => {
  it('have a moment in words, each', () => {
    expect(rules.length).toBeGreaterThan(30);
    expect(rules.filter(({ key }) => ruleWhen({ key }) === '')).toEqual([]);
  });

  it('are called an example where the server says that they are one', () => {
    const examples = rules.filter(({ description }) => description.includes('is an example'));
    expect(examples.length).toBeGreaterThan(0);
    expect(
      examples.filter(({ key }) => !isOnlyExample({ key, source: 'platform', published: true })),
    ).toEqual([]);
  });
});

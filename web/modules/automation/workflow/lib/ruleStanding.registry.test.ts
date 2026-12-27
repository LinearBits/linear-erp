import { readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { readLogicCatalog } from './logicCatalog';
import { isOnlyExample, ruleWhen } from './ruleStanding';

const CATALOG = resolve(
  __dirname,
  '../../../../../backend/internal/modules/workflow/logic/catalog',
);
const ENTRY =
  /Key:\s+"([^"]+)",\s+Title:\s+"([^"]+)",\s+Description:\s+"((?:[^"\\]|\\.)*)",\s+Hook:\s+&Hook\{When: "([^"]+)"\},(\s+Example:\s+true,)?/g;

/** The rules that come with the ERP, as the server lists them. */
const rules = readLogicCatalog({
  entries: readdirSync(CATALOG)
    .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
    .flatMap((file) => [...readFileSync(resolve(CATALOG, file), 'utf8').matchAll(ENTRY)])
    .map(([, key, title, description, when, example]) => ({
      key,
      title,
      description,
      hook: { when },
      ...(example ? { example: true } : {}),
      source: 'platform_default',
      published: true,
    })),
});

describe('the rules the server comes with', () => {
  it('have a moment in words, each', () => {
    expect(rules.length).toBeGreaterThan(30);
    expect(rules.filter((rule) => !/^(When|Every) /.test(ruleWhen(rule)))).toEqual([]);
  });

  it('are called an example where the server says that they are one', () => {
    const examples = rules.filter(({ description }) => description.includes('is an example'));
    expect(examples.length).toBeGreaterThan(0);
    expect(rules.filter(isOnlyExample).map(({ key }) => key)).toEqual(
      examples.map(({ key }) => key),
    );
  });
});

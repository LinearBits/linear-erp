import { readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { isChosenInput, schemaRuleFields } from './ruleFields';

const CATALOG = resolve(
  __dirname,
  '../../../../../backend/internal/modules/workflow/logic/catalog',
);
const ID_FIELD = /^\s*"(\w+_id)":\s*(\{ "type": "string",.*\}),?$/gm;

/** A name of the company's own for a row, and a record of whatever type is sent for approval. */
const NO_ONE_KIND = new Set(['rule_id', 'entity_id']);

/** The fields of the ERP's own rules that hold the id of a record, as the server's schemas name them. */
const ids = readdirSync(CATALOG)
  .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  .flatMap((file) => [...readFileSync(resolve(CATALOG, file), 'utf8').matchAll(ID_FIELD)])
  .map(([, name = '', schema = '{}']) => ({ name, schema: JSON.parse(schema) as unknown }))
  .filter(({ name }) => !NO_ONE_KIND.has(name));

describe('the records the rules of the ERP ask about', () => {
  it('are chosen by their names, not typed as ids', () => {
    expect(ids.length).toBeGreaterThan(20);
    const typed = ids.filter(({ name, schema }) => {
      const [field] = schemaRuleFields({ properties: { [name]: schema } });
      return !field?.record || !isChosenInput(name);
    });
    expect(typed.map(({ name }) => name)).toEqual([]);
  });
});

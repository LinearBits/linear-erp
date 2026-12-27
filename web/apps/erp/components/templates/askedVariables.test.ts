import { templateVariables } from '@linearbits/shared/templates';
import { describe, expect, it } from 'vitest';
import { askedVariables } from './askedVariables';

const PAYLOAD = {
  body: 'Hello {{name}}{{#if stage is "ends"}} until {{end_date}}{{else}} from {{start_date}}{{/if}}{{#if code}} with {{code}}{{/if}}',
};
const VARIABLES = templateVariables({ payload: PAYLOAD });
const keys = (values: Record<string, string>) =>
  askedVariables(PAYLOAD, VARIABLES, values).map((variable) => variable.key);

describe('askedVariables', () => {
  it('asks only for what the chosen version prints', () => {
    expect(keys({ stage: 'ends' })).toEqual(['name', 'stage', 'end_date', 'code']);
    expect(keys({ stage: 'starts' })).toEqual(['name', 'stage', 'start_date', 'code']);
  });

  it('keeps asking for an optional answer that is still empty', () => {
    expect(keys({})).toContain('code');
  });
});

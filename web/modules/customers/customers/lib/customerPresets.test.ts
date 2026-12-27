import { expect, it } from 'vitest';
import { CUSTOMER_PRESETS } from './customerPresets';

it('gives credit or takes tax off only where the preset is about it', () => {
  const setting = (key: string) =>
    CUSTOMER_PRESETS.filter(({ values }) => values[key] === true).map(({ id }) => id);
  expect(setting('allow_credit')).toEqual(['company-account']);
  expect(setting('tax_exempt')).toEqual(['tax-exempt']);
});

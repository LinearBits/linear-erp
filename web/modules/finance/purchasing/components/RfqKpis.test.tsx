/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { Comparison } from '../lib/quoteCompare';
import { RfqKpis } from './RfqKpis';

afterEach(cleanup);

const empty: Comparison = {
  lines: [],
  columns: [],
  bestPrice: new Map(),
  cheapestId: '',
  fastestId: '',
  saving: 0,
};

function renderKpis(state: 'failed' | 'ready', invited = 3) {
  render(
    <RfqKpis
      state={state}
      busy={false}
      comparison={empty}
      quoted={0}
      invited={invited}
      waiting={invited}
      currency="USD"
      supplierName={() => 'Acme'}
    />,
  );
  return screen.getByLabelText('Quotes').textContent ?? '';
}

describe('RfqKpis', () => {
  it('does not claim there is no complete quote when the quotes did not load', () => {
    const text = renderKpis('failed');
    expect(text).not.toContain('No complete quote yet');
    expect(text).not.toContain('Lead times compared');
    expect(text).not.toContain('still to reply');
  });

  it('says no complete quote has come in once the quotes are read', () => {
    const text = renderKpis('ready');
    expect(text).toContain('No complete quote yet');
    expect(text).toContain('3 still to reply');
  });

  it('does not say everyone replied when no supplier was asked', () => {
    const text = renderKpis('ready', 0);
    expect(text).toContain('No supplier asked yet');
    expect(text).not.toContain('Everyone replied');
    expect(document.querySelector('[data-tone="good"]')).toBeNull();
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LogicRule } from '../lib/logicCatalog';
import { RuleCatalogGate } from './RuleCatalogGate';

const RULE: LogicRule = {
  key: 'pricing.volume_discount',
  title: 'Volume discount',
  description: '',
  module: 'pricing',
  kind: 'decision',
  representation: 'table',
  status: 'published',
  source: 'platform',
  published: true,
  hasUnpublishedChanges: false,
  tags: [],
  inputs: [],
  outputs: [],
  sample: {},
};

function renderGate(
  data: readonly LogicRule[] | undefined,
  error: string | null,
  reload = vi.fn(),
) {
  render(
    <MemoryRouter>
      <RuleCatalogGate catalog={{ data, error, reload }}>
        <p>Studio tabs</p>
      </RuleCatalogGate>
    </MemoryRouter>,
  );
  return reload;
}

afterEach(cleanup);

describe('RuleCatalogGate', () => {
  it('holds the tabs back while the rules load', () => {
    renderGate(undefined, null);
    expect(screen.getByRole('status', { name: 'Loading the business rules' })).toBeTruthy();
    expect(screen.queryByText('Studio tabs')).toBeNull();
  });

  it('points to the rule catalog when there is no rule to author', () => {
    renderGate([], null);
    expect(screen.getByText('No business rules to author')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the rule catalog' })).toBeTruthy();
    expect(screen.queryByText('Studio tabs')).toBeNull();
  });

  it('keeps the tabs on screen when a refresh of the rules fails', () => {
    const reload = renderGate([RULE], 'Offline');
    expect(screen.getByText('Could not load the latest business rules. Offline')).toBeTruthy();
    expect(screen.getByText('Studio tabs')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it('shows only the tabs once the rules are read', () => {
    renderGate([RULE], null);
    expect(screen.getByText('Studio tabs')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });
});

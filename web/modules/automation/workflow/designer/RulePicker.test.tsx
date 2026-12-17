// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LogicRule } from '../lib/logicCatalog';

const mocks = vi.hoisted(() => ({
  rules: undefined as readonly LogicRule[] | undefined,
  error: null as string | null,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: mocks.rules,
    error: mocks.error,
    errorStatus: null,
    loading: !mocks.rules && !mocks.error,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));

import { branchCondition, RulePicker } from './RulePicker';

const rule = (key: string, patch: Partial<LogicRule> = {}): LogicRule => ({
  key,
  title: key,
  description: '',
  module: 'Sales',
  kind: 'decision',
  representation: 'table',
  status: 'active',
  source: 'platform',
  published: false,
  hasUnpublishedChanges: false,
  tags: [],
  inputs: [],
  outputs: [],
  sample: {},
  ...patch,
});

function renderPicker(value: string, onValue = vi.fn()) {
  render(
    <MemoryRouter>
      <RulePicker label="Business rule" required value={value} stepId="check" onValue={onValue} />
    </MemoryRouter>,
  );
  return onValue;
}

afterEach(() => {
  cleanup();
  mocks.rules = undefined;
  mocks.error = null;
});

describe('RulePicker', () => {
  it('offers the catalog by module and says how to branch on the decision', () => {
    mocks.rules = [
      rule('sales.credit_check', {
        title: 'Credit check',
        description: 'Holds orders over the credit limit.',
        outputs: ['approved', 'reason'],
        outputTypes: { approved: 'boolean', reason: 'string' },
        published: true,
        source: 'company',
      }),
      rule('pricing.resolve', { title: 'Price resolution', module: 'Pricing' }),
    ];
    const onValue = renderPicker('sales.credit_check');

    const select = screen.getByRole('combobox', { name: /Business rule/ });
    expect(screen.getByRole('group', { name: 'Sales' })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Pricing' })).toBeTruthy();
    expect(screen.getByText(/Uses this company’s published version/)).toBeTruthy();
    expect(screen.getByText('approved, reason')).toBeTruthy();
    expect(screen.getByText('{{ node["check"].outputs.output.approved == true }}')).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'Open in Logic Studio' }).getAttribute('href'),
    ).toContain('rule=sales.credit_check');

    fireEvent.change(select, { target: { value: 'pricing.resolve' } });
    expect(onValue).toHaveBeenCalledWith('pricing.resolve');
  });

  it('says an unpublished rule runs the inherited default', () => {
    mocks.rules = [rule('pricing.resolve', { title: 'Price resolution', source: 'tenant' })];
    renderPicker('pricing.resolve');
    expect(screen.getByText(/Uses the workspace default until/)).toBeTruthy();
  });

  it('warns that an unpublished custom table must be published for live runs', () => {
    mocks.rules = [
      rule('custom.shipping_tier', {
        title: 'Shipping tier',
        module: 'custom',
        source: 'company',
        published: false,
      }),
    ];
    renderPicker('custom.shipping_tier');
    expect(screen.getByRole('group', { name: 'Custom tables' })).toBeTruthy();
    expect(
      screen.getByText(/Draft custom table — publish in Logic Studio before running live/),
    ).toBeTruthy();
  });

  it('flags a key that is not in the catalog and keeps it', () => {
    mocks.rules = [rule('sales.credit_check')];
    renderPicker('sales.gone');
    expect(screen.getByText('Not a business rule of this company')).toBeTruthy();
    expect(
      (screen.getByRole('combobox', { name: /Business rule/ }) as HTMLSelectElement).value,
    ).toBe('sales.gone');
  });

  it('takes a typed key when the catalog cannot load', () => {
    mocks.error = 'Forbidden';
    const onValue = renderPicker('');
    fireEvent.change(screen.getByRole('textbox', { name: /Business rule/ }), {
      target: { value: 'sales.credit_check' },
    });
    expect(onValue).toHaveBeenCalledWith('sales.credit_check');
  });

  it('offers no process, and says why one already chosen cannot be decided', () => {
    mocks.rules = [
      rule('sales.credit_check', { title: 'Credit check' }),
      rule('approval.route', { title: 'Approval routing', kind: 'process' }),
    ];
    renderPicker('approval.route');
    expect(screen.queryByRole('option', { name: 'Approval routing' })).toBeNull();
    expect(screen.getByText(/Approval routing is a process/)).toBeTruthy();
  });

  it('suggests a condition that fits the type of what the rule decides', () => {
    const at = (outputs: string[], outputTypes: Record<string, string>) =>
      branchCondition(rule('r', { outputs, outputTypes }), 'check');
    expect(at(['price', 'approved'], { price: 'number', approved: 'boolean' })).toBe(
      '{{ node["check"].outputs.output.approved == true }}',
    );
    expect(at(['price'], { price: 'number' })).toBe('{{ node["check"].outputs.output.price > 0 }}');
    expect(at(['tier'], { tier: 'string' })).toBe('{{ node["check"].outputs.output.tier == "…" }}');
    expect(at(['tier'], {})).toBe('{{ node["check"].outputs.output.tier != null }}');
  });
});

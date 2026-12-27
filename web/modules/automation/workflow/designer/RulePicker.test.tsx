// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LogicRule } from '../lib/logicCatalog';

const mocks = vi.hoisted(() => ({
  rules: undefined as readonly LogicRule[] | undefined,
  error: null as string | null,
  mayOpen: true,
}));

vi.mock('@erp/components/automationAccess', () => ({
  useAutomationAccess: () => ({ rules: mocks.mayOpen, editRules: mocks.mayOpen }),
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
  module: 'sales',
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

const picker = () => screen.getByRole<HTMLInputElement>('combobox', { name: 'Business rule' });
/** The names on offer, with the app and the note each stands under. */
function offered(): (string | null)[] {
  fireEvent.focus(picker());
  return screen.queryAllByRole('option').map((option) => option.textContent);
}

afterEach(() => {
  cleanup();
  mocks.rules = undefined;
  mocks.error = null;
  mocks.mayOpen = true;
});

describe('RulePicker', () => {
  it('offers the rules by name and app, and says what the chosen one answers', () => {
    mocks.rules = [
      rule('sales.credit_check', {
        title: 'Credit check',
        description: 'Holds orders over the credit limit.',
        outputs: ['approved', 'reason'],
        outputTypes: { approved: 'boolean', reason: 'string' },
        outputFields: [
          { path: 'approved', label: 'Approved', kind: 'yes_no' },
          { path: 'reason', label: 'Reason', kind: 'text' },
        ],
        published: true,
        source: 'company',
      }),
      rule('pricing.resolve', { title: 'Price resolution', module: 'pricing' }),
    ];
    const onValue = renderPicker('sales.credit_check');
    expect(picker().value).toBe('Credit check');
    expect(
      screen.getByText(/Holds orders over the credit limit\. Your version answers\./),
    ).toBeTruthy();
    expect(screen.getByText(/It answers: Approved and Reason\./)).toBeTruthy();
    expect(screen.getByText('{{ node["check"].outputs.output.approved == true }}')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the rule' }).getAttribute('href')).toContain(
      'rule=sales.credit_check',
    );

    expect(offered()).toHaveLength(2);
    expect(screen.getByText('Pricing')).toBeTruthy();
    fireEvent.click(screen.getByRole('option', { name: /Price resolution/ }));
    expect(onValue).toHaveBeenCalledWith('pricing.resolve');
  });

  // The ERP asks these by itself, before it saves a record or runs an action.
  it('offers no rule that stands before a record or an action, and says why one cannot stay', () => {
    mocks.rules = [
      rule('sales.credit_check', { title: 'Credit check' }),
      rule('record.salesorder.create', { title: 'Large orders', source: 'company' }),
      rule('action.sellMembership', { title: 'Members only', source: 'company' }),
    ];
    renderPicker('record.salesorder.create');
    expect(
      screen.getByText(/The ERP asks “Large orders” by itself, so a step cannot\./),
    ).toBeTruthy();
    expect(offered().join()).toContain('Credit check');
    expect(offered().join()).not.toMatch(/Large orders|Members only/);
  });

  it('says which version answers', () => {
    mocks.rules = [
      rule('pricing.resolve', { title: 'Price resolution', source: 'tenant', published: true }),
      rule('sales.credit_check', {
        title: 'Credit check',
        source: 'company',
        hasUnpublishedChanges: true,
      }),
      rule('custom.shipping_tier', {
        title: 'Shipping tier',
        module: 'custom',
        source: 'company',
        hasUnpublishedChanges: true,
      }),
    ];
    renderPicker('pricing.resolve');
    expect(screen.getByText(/The version your workspace set/)).toBeTruthy();
    cleanup();
    renderPicker('sales.credit_check');
    expect(screen.getByText(/The standard version answers until you publish yours\./)).toBeTruthy();
    cleanup();
    renderPicker('custom.shipping_tier');
    expect(screen.getByText(/It is not published\. A test run tries it as it is/)).toBeTruthy();
    expect(offered().join()).toMatch(/Shipping tier.*not published/);
  });

  it('flags a rule that is gone and keeps what the step names', () => {
    mocks.rules = [rule('sales.credit_check')];
    const onValue = renderPicker('sales.gone');
    expect(screen.getByText('This rule is no longer there. Choose another one.')).toBeTruthy();
    expect(picker().value).toBe('sales.gone');
    expect(onValue).not.toHaveBeenCalled();
  });

  it('takes a typed key when the rules cannot load', () => {
    mocks.error = 'Forbidden';
    const onValue = renderPicker('');
    fireEvent.change(screen.getByRole('textbox', { name: /Business rule/ }), {
      target: { value: 'sales.credit_check' },
    });
    expect(onValue).toHaveBeenCalledWith('sales.credit_check');
  });

  it('offers no process, and says why one already chosen cannot be asked', () => {
    mocks.rules = [
      rule('sales.credit_check', { title: 'Credit check' }),
      rule('approval.route', { title: 'Approval routing', kind: 'process' }),
    ];
    renderPicker('approval.route');
    expect(screen.getByText(/“Approval routing” works in steps of its own/)).toBeTruthy();
    expect(offered().join()).not.toContain('Approval routing');
  });

  it('links to the rule only for somebody who may see rules', () => {
    mocks.mayOpen = false;
    mocks.rules = [rule('sales.credit_check', { title: 'Credit check' })];
    renderPicker('sales.credit_check');
    expect(screen.queryByRole('link')).toBeNull();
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

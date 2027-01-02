/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastContext } from '@linearbits/shared/ui/toast';
import { noticeRuleRefusal } from '@erp-platform/api/ruleRefusal';
import type { AutomationAccess } from './automationAccess';
import { ErpFormError } from './ErpFormError';
import {
  LogicFlowButton,
  logicFlowFallbackPath,
  LogicFlowInlineLink,
  LogicFlowLink,
} from './LogicFlowButton';
import { LogicFlowHost } from './LogicFlowHost';
import type { LogicFlowDialogProps } from './logicFlowContext';
import { RuleRefusals } from './RuleRefusals';

const mocks = vi.hoisted(() => ({ access: {} as AutomationAccess }));
vi.mock('./automationAccess', () => ({ useAutomationAccess: () => mocks.access }));

const ALL_ACCESS: AutomationAccess = {
  any: true,
  rules: true,
  editRules: true,
  workflows: true,
  createWorkflows: true,
  editWorkflows: true,
  runWorkflows: true,
  chains: true,
  createChains: true,
};

function FakeDialog({ stack, onPush, onPop, onJump, onClose }: LogicFlowDialogProps) {
  const active = stack[stack.length - 1];
  if (!active) return null;
  return (
    <div role="dialog" aria-label="Fake logic flow">
      <p data-testid="dialog-active">
        {active.kind}:{active.id}:{stack.length}
      </p>
      <button
        tabIndex={0}
        type="button"
        onClick={() => onPush({ kind: 'rule', id: 'sales.credit_check', title: 'Credit' })}
      >
        Drill rule
      </button>
      <button tabIndex={0} type="button" onClick={onPop}>
        Back
      </button>
      <button tabIndex={0} type="button" onClick={() => onJump(0)}>
        Jump root
      </button>
      <button tabIndex={0} type="button" onClick={onClose}>
        Close
      </button>
    </div>
  );
}

function LocationReadout() {
  const { pathname, search } = useLocation();
  return (
    <span data-testid="location">
      {pathname}
      {search}
    </span>
  );
}

beforeEach(() => {
  mocks.access = { ...ALL_ACCESS };
});

afterEach(() => {
  cleanup();
});

describe('LogicFlowHost and triggers', () => {
  it('opens the lazy dialog on plain click and supports breadcrumb push/pop/jump/close', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/sales/orders']}>
        <LogicFlowHost loadDialog={async () => ({ default: FakeDialog })}>
          <LogicFlowButton target={{ kind: 'workflow', id: 'wf-1', title: 'Approve PO' }}>
            View flow
          </LogicFlowButton>
          <LocationReadout />
        </LogicFlowHost>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('link', { name: 'View flow' }));
    await waitFor(() =>
      expect(screen.getByTestId('dialog-active').textContent).toBe('workflow:wf-1:1'),
    );
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/orders');

    fireEvent.click(screen.getByRole('button', { name: 'Drill rule' }));
    expect(screen.getByTestId('dialog-active').textContent).toBe('rule:sales.credit_check:2');

    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(screen.getByTestId('dialog-active').textContent).toBe('workflow:wf-1:1');

    fireEvent.click(screen.getByRole('button', { name: 'Drill rule' }));
    fireEvent.click(screen.getByRole('button', { name: 'Jump root' }));
    expect(screen.getByTestId('dialog-active').textContent).toBe('workflow:wf-1:1');

    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('preserves route navigation for Cmd/Ctrl-click and outside LogicFlowHost', () => {
    render(
      <MemoryRouter initialEntries={['/erp/sales']}>
        <LogicFlowLink target={{ kind: 'rule', id: 'tax.determine_rate', title: 'Tax' }}>
          Tax rule
        </LogicFlowLink>
        <LocationReadout />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('link', { name: 'Tax rule' }));
    expect(screen.getByTestId('location').textContent).toBe(
      '/erp/workflow/logic-studio?rule=tax.determine_rate',
    );
    expect(logicFlowFallbackPath({ kind: 'table', id: 'tbl-42' })).toBe(
      '/erp/workflow/logic-studio?id=tbl-42',
    );
  });

  it('gates buttons and inline links by rule and workflow view permissions', () => {
    mocks.access = { ...ALL_ACCESS, rules: false, workflows: true };
    render(
      <MemoryRouter>
        <LogicFlowHost loadDialog={async () => ({ default: FakeDialog })}>
          <LogicFlowButton target={{ kind: 'rule', id: 'pricing.resolve' }}>
            Rule flow
          </LogicFlowButton>
          <LogicFlowInlineLink target={{ kind: 'rule', id: 'pricing.resolve' }}>
            Inline rule
          </LogicFlowInlineLink>
          <LogicFlowButton target={{ kind: 'workflow', id: 'wf-2' }}>Workflow flow</LogicFlowButton>
        </LogicFlowHost>
      </MemoryRouter>,
    );
    expect(screen.queryByRole('link', { name: 'Rule flow' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Inline rule' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Workflow flow' })).toBeTruthy();
  });

  it('opens the in-place Logic Flow dialog when clicking See the rule on a refusal', async () => {
    const pushToast = vi.fn();
    const message = 'Discount exceeds maximum allowed percentage.';
    noticeRuleRefusal(message, { rule: 'sales.discount_approval', rule_title: 'Discount rule' });

    render(
      <MemoryRouter>
        <ToastContext.Provider value={{ push: pushToast }}>
          <LogicFlowHost loadDialog={async () => ({ default: FakeDialog })}>
            <RuleRefusals>
              <ErpFormError>{message}</ErpFormError>
            </RuleRefusals>
          </LogicFlowHost>
        </ToastContext.Provider>
      </MemoryRouter>,
    );

    const link = screen.getByRole('link', { name: /See the rule/ });
    fireEvent.click(link);
    await waitFor(() =>
      expect(screen.getByTestId('dialog-active').textContent).toBe(
        'rule:sales.discount_approval:1',
      ),
    );
  });
});

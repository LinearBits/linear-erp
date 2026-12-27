// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useToast } from '@linearbits/sdk/ui';
import { ToastContext } from '@linearbits/shared/ui/toast';
import { noticeRuleRefusal } from '@erp-platform/api/ruleRefusal';
import { ErpFormError } from './ErpFormError';
import { RuleRefusals } from './RuleRefusals';

const access = vi.hoisted(() => ({ rules: true }));
vi.mock('./automationAccess', () => ({ useAutomationAccess: () => access }));

const MESSAGE = 'A discount above 20% needs the store manager.';
const RULE = '/erp/workflow/logic-studio?rule=custom.big_discounts';
const push = vi.fn();

function Page({ message }: { readonly message: string }) {
  const toast = useToast();
  return (
    <>
      <ErpFormError>{message}</ErpFormError>
      <button type="button" tabIndex={0} onClick={() => toast.push(message, 'error')}>
        fail
      </button>
      <button type="button" tabIndex={0} onClick={() => toast.push(message, 'success')}>
        succeed
      </button>
      <button
        type="button"
        tabIndex={0}
        onClick={() => toast.push(message, 'error', { label: 'Retry', onClick: () => {} })}
      >
        fail with a retry
      </button>
    </>
  );
}

const show = (message: string) =>
  render(
    <MemoryRouter>
      <ToastContext.Provider value={{ push }}>
        <RuleRefusals>
          <Page message={message} />
        </RuleRefusals>
      </ToastContext.Provider>
    </MemoryRouter>,
  );

beforeEach(() => {
  access.rules = true;
  push.mockReset();
  noticeRuleRefusal(MESSAGE, { rule: 'custom.big_discounts', rule_title: 'Big discounts' });
});
afterEach(cleanup);

describe('RuleRefusals', () => {
  it('leads the error of a form to the rule that refused, and names the rule', () => {
    show(MESSAGE);
    const link = screen.getByRole('link', { name: 'See the rule “Big discounts”' });
    expect(link.getAttribute('href')).toBe(RULE);
    expect(link.getAttribute('target')).toBe('_blank');
    expect(screen.getByRole('alert').textContent).toContain(MESSAGE);
  });

  it('does not name the rule twice when its message does already', () => {
    const named = 'Your company’s rule "Big discounts" does not allow this.';
    noticeRuleRefusal(named, { rule: 'custom.big_discounts', rule_title: 'Big discounts' });
    show(named);
    expect(screen.getByRole('link', { name: 'See the rule' })).toBeTruthy();
  });

  it('gives the toast of a refusal the way to the rule, and leaves others alone', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null);
    show(MESSAGE);
    fireEvent.click(screen.getByRole('button', { name: 'fail' }));
    const [message, tone, action] = push.mock.calls[0] ?? [];
    expect([message, tone, action.label]).toEqual([MESSAGE, 'error', 'See the rule']);
    act(() => action.onClick());
    expect(open).toHaveBeenCalledWith(RULE, '_blank', 'noopener');

    fireEvent.click(screen.getByRole('button', { name: 'succeed' }));
    expect(push.mock.calls[1]).toEqual([MESSAGE, 'success', undefined]);
    fireEvent.click(screen.getByRole('button', { name: 'fail with a retry' }));
    expect(push.mock.calls[2]?.[2]).toMatchObject({ label: 'Retry' });
    open.mockRestore();
  });

  it('shows only the message to a person who may not see rules', () => {
    access.rules = false;
    show(MESSAGE);
    expect(screen.getByRole('alert').textContent).toBe(MESSAGE);
    fireEvent.click(screen.getByRole('button', { name: 'fail' }));
    expect(push.mock.calls[0]).toEqual([MESSAGE, 'error', undefined]);
  });

  it('has no link for a failure that no rule caused', () => {
    show('The connection dropped.');
    expect(screen.queryByRole('link')).toBeNull();
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityAction } from '@erp/kit/entity';
import { SUBSCRIPTION_ACTIONS } from '../lib/actions';
import { StepDialog } from './StepDialog';

afterEach(cleanup);

const record = { id: 's1', customer_name: 'Acme', plan_name: 'Pro' };
const actionOf = (id: string): ErpEntityAction => {
  const action = SUBSCRIPTION_ACTIONS.find((a) => a.id === id);
  if (!action) throw new Error(`no ${id} action`);
  return action;
};

describe('StepDialog', () => {
  it('collects the optional cancel reason and passes it on', () => {
    const onRun = vi.fn();
    const step = { record, action: actionOf('cancel') };
    render(<StepDialog pending={step} busy={false} onRun={onRun} onClose={() => {}} />);
    expect(screen.getByText(/Stops future billing/)).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: 'Reason (optional)' }), {
      target: { value: '  Moved to a rival  ' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel subscription' }));
    expect(onRun).toHaveBeenCalledWith(step, 'Moved to a rival');
  });

  it('runs the cancel step without a reason when none is typed', () => {
    const onRun = vi.fn();
    const step = { record, action: actionOf('cancel') };
    render(<StepDialog pending={step} busy={false} onRun={onRun} onClose={() => {}} />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel subscription' }));
    expect(onRun).toHaveBeenCalledWith(step, '');
  });

  it('asks for a required reason before running', () => {
    const onRun = vi.fn();
    const step = {
      record,
      action: { ...actionOf('cancel'), reason: { label: 'Why', required: true } },
    };
    render(<StepDialog pending={step} busy={false} onRun={onRun} onClose={() => {}} />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel subscription' }));
    expect(onRun).not.toHaveBeenCalled();
    const box = screen.getByRole('textbox', { name: 'Why' });
    expect(box.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByRole('alert').textContent).toContain('Say why');
    expect(document.activeElement).toBe(box);
  });

  it('asks before a typed reason is lost, and closes at once without one', () => {
    const onClose = vi.fn();
    const step = { record, action: actionOf('cancel') };
    render(<StepDialog pending={step} busy={false} onRun={vi.fn()} onClose={onClose} />);
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByRole('textbox', { name: 'Reason (optional)' }), {
      target: { value: 'Moved' },
    });
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('confirms a step that has no reason with a plain dialog', () => {
    const onRun = vi.fn();
    const step = {
      record,
      action: { ...actionOf('pause'), confirm: 'Stops billing for now.' },
    };
    render(<StepDialog pending={step} busy={false} onRun={onRun} onClose={() => {}} />);
    expect(screen.queryByRole('textbox')).toBeNull();
    expect(screen.getByText('Pause Acme?')).toBeTruthy();
    const confirm = screen.getByRole('button', { name: 'Pause' });
    expect(confirm.getAttribute('data-variant')).toBe('primary');
    fireEvent.click(confirm);
    expect(onRun).toHaveBeenCalledWith(step, '');
  });

  it('styles the confirmation of a destructive step as danger', () => {
    const step = {
      record,
      action: { ...actionOf('pause'), danger: true, confirm: 'Stops billing for now.' },
    };
    render(<StepDialog pending={step} busy={false} onRun={vi.fn()} onClose={() => {}} />);
    const dialog = screen.getByRole('alertdialog', { name: 'Pause Acme?' });
    expect(within(dialog).getByRole('button', { name: 'Pause' }).getAttribute('data-variant')).toBe(
      'danger',
    );
  });

  it('disables the reason textarea while busy', () => {
    const step = { record, action: actionOf('cancel') };
    render(<StepDialog pending={step} busy={true} onRun={vi.fn()} onClose={() => {}} />);
    expect(
      (screen.getByRole('textbox', { name: 'Reason (optional)' }) as HTMLTextAreaElement).disabled,
    ).toBe(true);
  });
});

import { describe, expect, it } from 'vitest';
import type { ErpEntityAction } from '@erp/kit/entity';
import { actionDoneText, actionDoneTone } from './entityActions';

const confirm = {
  id: 'confirm',
  label: 'Confirm',
  from: ['pending'],
  run: async () => null,
  done: 'Sales order confirmed',
} as unknown as ErpEntityAction;

describe('actionDoneText', () => {
  it('keeps the action message when the save went through', () => {
    expect(actionDoneText(confirm, { id: 1, status: 'confirmed' })).toBe('Sales order confirmed');
    expect(actionDoneText(confirm, undefined)).toBe('Sales order confirmed');
  });

  it('says the order was sent for approval when the server held it', () => {
    expect(actionDoneText(confirm, { status: 'pending_approval' })).toBe('Sent for approval');
    expect(
      actionDoneText(confirm, {
        status: 'pending_approval',
        approval_note: ' Over the credit limit. ',
      }),
    ).toBe('Sent for approval. Over the credit limit.');
  });

  it('passes on what the server warns about, and marks it as a warning', () => {
    const closed = { session: { id: 's1' }, warning: ' The drawer was not counted ' };
    expect(actionDoneText(confirm, closed)).toBe(
      'Sales order confirmed. The drawer was not counted',
    );
    expect(actionDoneTone(closed)).toBe('warn');
    expect(actionDoneTone({ status: 'confirmed' })).toBe('success');
    expect(actionDoneTone(undefined)).toBe('success');
  });
});

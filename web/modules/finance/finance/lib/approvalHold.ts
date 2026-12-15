import type { ErpActionInput, ErpRecord } from '@erp/kit/entity';

type Answer = Readonly<Record<string, unknown>>;

/**
 * A lifecycle step an approval chain may hold (issuing a bill, completing a
 * supplier payment, posting a journal): when the server held the record for
 * its approvers instead, the step answers `status: pending_approval`, which
 * the action toast reports as sent for approval (`actionDoneText`).
 */
export function heldForApproval(
  run: (record: ErpRecord, input: ErpActionInput) => Promise<unknown>,
  held: (answer: Answer) => boolean,
): (record: ErpRecord, input: ErpActionInput) => Promise<unknown> {
  return async (record, input) => {
    const answer = await run(record, input);
    return answer && typeof answer === 'object' && held(answer as Answer)
      ? { ...answer, status: 'pending_approval' }
      : answer;
  };
}

/** `postJournal` routed the journal to its approval chain (`message: "pending"`) instead of posting it. */
export function journalPostHeld(answer: unknown): boolean {
  return (
    Boolean(answer) && typeof answer === 'object' && (answer as Answer)['message'] === 'pending'
  );
}

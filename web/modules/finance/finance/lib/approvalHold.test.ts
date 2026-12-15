import { describe, expect, it } from 'vitest';
import { journalPostHeld } from './approvalHold';

describe('journalPostHeld', () => {
  it('reads the postJournal answer for a journal routed to its approval chain', () => {
    expect(journalPostHeld({ success: true, journal_id: 'j1', message: 'pending' })).toBe(true);
    expect(journalPostHeld({ success: true, journal_id: 'j1', message: 'JE-0007' })).toBe(false);
    expect(journalPostHeld({ success: true, message: 'journal already posted' })).toBe(false);
    expect(journalPostHeld(null)).toBe(false);
  });
});

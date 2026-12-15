import { describe, expect, it } from 'vitest';
import { ledgerEntryType, ledgerType, programStatus } from './loyaltyOptions';

describe('loyalty options', () => {
  it('labels ledger kinds case-insensitively and keeps an unknown kind’s raw name', () => {
    expect(ledgerType('earn')).toMatchObject({ label: 'Earned', tone: 'good' });
    expect(ledgerType('RETURN_RESTORE').label).toBe('Restored');
    expect(ledgerType('BONUS')).toEqual({ value: 'BONUS', label: 'BONUS', tone: 'neutral' });
    expect(ledgerType(undefined).label).toBe('Entry');
  });

  it('labels points taken back by hand apart from a voided sale', () => {
    expect(
      ledgerEntryType({ transaction_type: 'VOID', reference_type: 'CORRECTION', points: -20 }),
    ).toMatchObject({ label: 'Taken back', tone: 'warn' });
    expect(ledgerEntryType({ transaction_type: 'VOID', reference_type: 'SALE' }).label).toBe(
      'Voided',
    );
    expect(ledgerEntryType({ transaction_type: 'EARN', reference_type: 'GOODWILL' }).label).toBe(
      'Earned',
    );
  });

  it('tones program statuses and capitalises an unknown one', () => {
    expect(programStatus('ACTIVE')).toMatchObject({ value: 'active', tone: 'good' });
    expect(programStatus('draft').tone).toBe('warn');
    expect(programStatus('paused')).toEqual({ value: 'paused', label: 'Paused', tone: 'neutral' });
    expect(programStatus(null).label).toBe('—');
  });
});

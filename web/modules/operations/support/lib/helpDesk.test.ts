import { describe, expect, it } from 'vitest';
import { requestPayload, requestTarget, searchTerms } from './helpDesk';

describe('help desk', () => {
  const canAll = () => true;

  it('opens a ticket when tickets are on, else a case', () => {
    expect(requestTarget(new Set(['tickets', 'support']), canAll)?.entity).toBe('Ticket');
    expect(requestTarget(new Set(['support']), canAll)?.entity).toBe('SupportCase');
    expect(requestTarget(new Set(['sales']), canAll)).toBeNull();
    // No enablement data: every screen shows; the server decides.
    expect(requestTarget(new Set(), canAll)?.entity).toBe('Ticket');
    expect(
      requestTarget(new Set(['tickets', 'support']), (p) => p === 'supportcases:create')?.entity,
    ).toBe('SupportCase');
  });

  it('builds the request', () => {
    const now = new Date('2026-11-28T10:00:00Z');
    expect(
      requestPayload({ subject: '  Till   will not print ', details: ' ', priority: 'high' }, now),
    ).toEqual({
      payload: {
        subject: 'Till will not print',
        priority: 'high',
        channel: 'Help desk',
        opened_at: '2026-11-28T10:00:00.000Z',
      },
    });
    expect(
      requestPayload({ subject: 'Refund', details: 'Order 42', priority: 'normal' }, now),
    ).toMatchObject({ payload: { description: 'Order 42' } });
    expect(requestPayload({ subject: 'x', details: '', priority: 'low' })).toHaveProperty('error');
    expect(
      requestPayload({ subject: 'a'.repeat(201), details: '', priority: 'low' }),
    ).toHaveProperty('error');
  });

  it('trims the search', () => {
    expect(searchTerms('  a  reset   till pin  ')).toBe('reset till pin');
    expect(searchTerms('x')).toBe('');
  });
});

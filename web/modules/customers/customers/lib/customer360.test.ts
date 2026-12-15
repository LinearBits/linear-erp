import { describe, expect, it } from 'vitest';
import {
  customerDetails,
  interactionPayload,
  monthStart,
  parseInteractions,
  parseLoyaltyBalance,
  rankCustomers,
  statusOption,
} from './customer360';

describe('rankCustomers', () => {
  it('sums invoices and till sales per customer, largest first', () => {
    const ranked = rankCustomers(
      [
        { customer_id: 'a', customer_name: 'Amira', total: 100 },
        { customer_id: 'b', customer_name: 'Bassem', total: '250.5' },
        { customer_id: 'a', total: 50 },
      ],
      [{ customer_id: 'a', customer_name: 'Amira', total: 120 }],
    );
    expect(ranked).toEqual([
      { id: 'a', name: 'Amira', revenue: 270, other: [], documents: 3 },
      { id: 'b', name: 'Bassem', revenue: 250.5, other: [], documents: 1 },
    ]);
  });

  it('counts an invoice raised for a till sale once, as the sale', () => {
    const ranked = rankCustomers(
      [{ customer_id: 'a', total: 80, sale_id: 's1' }],
      [{ customer_id: 'a', customer_name: 'Amira', total: 80 }],
    );
    expect(ranked).toEqual([{ id: 'a', name: 'Amira', revenue: 80, other: [], documents: 1 }]);
  });

  it('ranks by revenue in the company currency, keeping invoices without a rate apart', () => {
    const ranked = rankCustomers(
      [
        {
          customer_id: 'a',
          customer_name: 'Amira',
          total: 1000,
          currency: 'USD',
          exchange_rate: 0.3,
        },
        { customer_id: 'b', customer_name: 'Bassem', total: 400, currency: 'KWD' },
        { customer_id: 'c', customer_name: 'Chadi', total: 9000, currency: 'EUR' },
      ],
      [],
      10,
      'revenue',
      'KWD',
    );
    expect(ranked).toEqual([
      { id: 'b', name: 'Bassem', revenue: 400, other: [], documents: 1 },
      { id: 'a', name: 'Amira', revenue: 300, other: [], documents: 1 },
      {
        id: 'c',
        name: 'Chadi',
        revenue: 0,
        other: [{ currency: 'EUR', amount: 9000 }],
        documents: 1,
      },
    ]);
  });

  it('leaves out walk-ins and limits the list', () => {
    const sales = Array.from({ length: 15 }, (_, i) => ({ customer_id: `c${i}`, total: i + 1 }));
    const ranked = rankCustomers([], [...sales, { customer_id: '', total: 999 }], 5);
    expect(ranked).toHaveLength(5);
    expect(ranked[0]?.id).toBe('c14');
    expect(ranked.some((r) => r.id === '')).toBe(false);
  });

  it('ranks by how often a customer bought, revenue breaking ties', () => {
    const ranked = rankCustomers(
      [],
      [
        { customer_id: 'a', customer_name: 'Amira', total: 500 },
        { customer_id: 'b', customer_name: 'Bassem', total: 20 },
        { customer_id: 'b', total: 30 },
        { customer_id: 'c', customer_name: 'Chadi', total: 10 },
        { customer_id: 'c', total: 60 },
      ],
      10,
      'documents',
    );
    expect(ranked.map((r) => r.id)).toEqual(['c', 'b', 'a']);
  });
});

describe('customer helpers', () => {
  it('lists the profile details with fallbacks', () => {
    const details = new Map(
      customerDetails({
        mobile: '0100',
        shipping_city: 'Cairo',
        shipping_country: 'EG',
        address: ' 1 Nile St ',
        tax_exempt: true,
      }),
    );
    expect(details.get('Phone')).toBe('0100');
    expect(details.get('City')).toBe('Cairo, EG');
    expect(details.get('Address')).toBe('1 Nile St');
    expect(details.get('Tax')).toBe('Exempt');
    expect(details.get('Marketing')).toBe('Not opted in');
    expect(details.get('Email')).toBe('');
  });

  it('finds the month start', () => {
    expect(monthStart('2026-11-28')).toBe('2026-11-01');
  });

  it('labels statuses, including ones it does not know', () => {
    expect(statusOption('VIP')).toMatchObject({ label: 'VIP', tone: 'accent' });
    expect(statusOption(undefined).value).toBe('active');
    expect(statusOption('on_hold')).toMatchObject({ label: 'on hold', tone: 'neutral' });
  });

  it('reads listInteractions', () => {
    const parsed = parseInteractions({
      interactions: [
        { id: '1', channel: 'call', subject: 'Renewal', body: 'Called', performed_by_name: 'Nour' },
        null,
      ],
      total: 7,
    });
    expect(parsed.total).toBe(7);
    expect(parsed.items).toHaveLength(1);
    expect(parsed.items[0]).toMatchObject({ channel: 'call', direction: 'internal', by: 'Nour' });
    expect(parseInteractions(undefined)).toEqual({ items: [], total: 0 });
  });

  it('builds the logInteraction payload and refuses an empty note', () => {
    const draft = {
      channel: 'email' as const,
      direction: 'outbound' as const,
      subject: ' Quote follow-up ',
      body: 'Sent the revised quote',
      outcome: '',
      followUp: '2026-12-02',
    };
    const built = interactionPayload('cust-1', draft);
    expect(built.ok && built.payload).toMatchObject({
      entity_type: 'customer',
      entity_id: 'cust-1',
      subject: 'Quote follow-up',
      follow_up_at: '2026-12-02',
    });
    expect(built.ok && 'outcome' in built.payload).toBe(false);
    // The server fills in the signed-in author; a blank one would wipe their name.
    expect(built.ok && 'performed_by' in built.payload).toBe(false);
    expect(built.ok && 'performed_by_name' in built.payload).toBe(false);
    expect(interactionPayload('cust-1', { ...draft, body: '  ' })).toEqual({
      ok: false,
      field: 'body',
      error: 'Write what happened.',
    });
    expect(interactionPayload('cust-1', { ...draft, followUp: 'soon' }).ok).toBe(false);
  });

  it('reads a loyalty balance', () => {
    expect(
      parseLoyaltyBalance({ customer_id: 'a', total_points: 120, total_earned: 200, tier: 'Gold' }),
    ).toMatchObject({ points: 120, earned: 200, redeemed: 0, tier: 'Gold', status: 'active' });
    expect(parseLoyaltyBalance(null)).toBeNull();
    expect(parseLoyaltyBalance({ unrelated: true })).toBeNull();
  });
});

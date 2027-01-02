import { describe, expect, it } from 'vitest';
import {
  addedPart,
  arrivedValue,
  askedLines,
  checkReceive,
  endedBefore,
  requestItem,
  resultLinks,
  settledText,
  settleRequest,
  sourceLink,
  startReceive,
  suggestedOutcome,
  type SettleDraft,
  type SourceLine,
} from './returnRequest';

const lamp = requestItem({
  id: 'i1',
  product_name: 'Lamp',
  quantity: 3,
  unit_price: 20,
  source_line: 0,
  condition: 'opened',
  disposition: 'restock',
});
const phone = requestItem({ id: 'i2', product_name: 'Phone', quantity: 2, source_line: 1 });
const source: readonly SourceLine[] = [
  { line: 0, name: 'Lamp', sold: 5, returnable: 3, unit_price: 20 },
  {
    line: 1,
    name: 'Phone',
    sold: 3,
    returnable: 3,
    unit_price: 100,
    serial_numbers: ['A', 'B', 'C'],
  },
];
const settle: SettleDraft = {
  outcome: 'refund',
  fee: '10',
  method: 'original_payment',
  session: '',
  cardDone: false,
  cardReference: '',
  account: '',
  reference: '',
};

describe('return requests', () => {
  it('shows the actual four-decimal return limit in validation', () => {
    const lines = [{ ...source[0]!, returnable: 0.0051 }];
    const { errors } = askedLines(lines, { 0: { quantity: '0.0052', condition: 'opened' } });
    expect(errors[0]).toContain('0.0051');
  });

  it('asks only for what is left to return', () => {
    const { asked, errors } = askedLines(source, {
      0: { quantity: '2', condition: 'damaged' },
      1: { quantity: '4', condition: 'new' },
    });
    expect(asked).toEqual([{ line: 0, quantity: 2, condition: 'damaged' }]);
    expect(errors[1]).toContain('Only 3');
    expect(askedLines(source, { 0: { quantity: 'two', condition: 'new' } }).errors[0]).toContain(
      'quantity of 0 or more',
    );
  });

  it('starts from what was approved and splits an item into conditions', () => {
    const draft = startReceive([lamp]);
    expect(draft['i1']).toMatchObject([{ quantity: '3', condition: 'opened' }]);
    const first = { ...draft['i1']![0]!, quantity: '2' };
    const second = addedPart(lamp, [first]);
    expect(second).toMatchObject({ quantity: '1', disposition: 'scrap' });
    const check = checkReceive([lamp], { i1: [first, second] }, source);
    expect(check.lines).toEqual([
      {
        item_id: 'i1',
        parts: [
          { quantity: 2, condition: 'opened', disposition: 'restock' },
          { quantity: 1, condition: 'damaged', disposition: 'scrap' },
        ],
      },
    ]);
    expect(check.arrived).toBe(3);
    expect(
      checkReceive([lamp], { i1: [first, { ...second, quantity: '2' }] }, source).itemErrors['i1'],
    ).toContain('3 was approved');
  });

  it('needs the serial number of each unit, once', () => {
    const [part] = startReceive([phone])['i2']!;
    const one = { ...part!, quantity: '1', picks: { serials: ['A'], batches: null } };
    expect(checkReceive([phone], { i2: [part!] }, source).errors['i2:0']?.units).toContain(
      'Choose 2 serial numbers',
    );
    expect(checkReceive([phone], { i2: [one, { ...one, key: 1 }] }, source).errors['i2:1']).toEqual(
      { units: 'A is chosen for another part already.' },
    );
    expect(checkReceive([phone], { i2: [one] }, source).lines[0]?.parts[0]).toMatchObject({
      serial_numbers: ['A'],
    });
    // Before it is linked nothing says which units were sold.
    expect(checkReceive([phone], { i2: [part!] }, undefined).errors).toEqual({});
  });

  it('matches source lines by line number and rejects batch over-allocation across split parts', () => {
    const gappedSource: readonly SourceLine[] = [
      {
        line: 5,
        name: 'Serum',
        sold: 3,
        returnable: 3,
        unit_price: 10,
        batches: [{ batch_number: 'B1', quantity: 2 }],
      },
    ];
    const serum = requestItem({ id: 'i3', product_name: 'Serum', quantity: 3, source_line: 5 });
    const first = {
      key: 0,
      quantity: '2',
      condition: 'opened',
      disposition: 'restock',
      picks: { serials: null, batches: { B1: '2' } },
    };
    const second = {
      key: 1,
      quantity: '1',
      condition: 'damaged',
      disposition: 'scrap',
      picks: { serials: null, batches: { B1: '1' } },
    };
    const check = checkReceive([serum], { i3: [first, second] }, gappedSource);
    expect(check.errors['i3:0']).toBeUndefined();
    expect(check.errors['i3:1']?.units).toContain('B1');
  });

  it('settles an invoice from an account and a till sale from a till', () => {
    expect(settleRequest('r', false, settle, [])).toMatchObject({ field: 'account' });
    expect(settleRequest('r', false, { ...settle, account: 'bank' }, [])).toEqual({
      payload: {
        id: 'r',
        outcome: 'refund',
        restocking_fee_percent: 10,
        payment_account_id: 'bank',
      },
    });
    const tills = [{ id: 's1', register_id: 'till' }];
    expect(settleRequest('r', true, { ...settle, method: 'cash' }, tills)).toMatchObject({
      field: 'session',
    });
    expect(
      settleRequest('r', true, { ...settle, method: 'cash', session: 's1', cardDone: true }, tills),
    ).toEqual({
      payload: {
        id: 'r',
        outcome: 'refund',
        restocking_fee_percent: 10,
        refund_method: 'cash',
        session_id: 's1',
        register_id: 'till',
      },
    });
    expect(settleRequest('r', true, { ...settle, outcome: 'store_credit', fee: '' }, [])).toEqual({
      payload: { id: 'r', outcome: 'store_credit', restocking_fee_percent: 0 },
    });
    expect(settleRequest('r', true, { ...settle, fee: '100' }, [])).toMatchObject({ field: 'fee' });
    expect(settleRequest('r', true, { ...settle, outcome: '' }, [])).toMatchObject({
      field: 'outcome',
    });
  });

  it('links a request to what it was for and what it made', () => {
    expect(sourceLink({ invoice_id: 'inv', source_number: 'INV-1' })).toMatchObject({
      label: 'Invoice INV-1',
      to: '/erp/sales/invoice?id=inv',
    });
    expect(sourceLink({ sale_id: 's', source_number: 'S-1' })?.to).toBe('/erp/pos/sales?record=s');
    expect(sourceLink({})).toBeNull();
    const row = {
      credit_note_id: 'cn',
      credit_note_number: 'CN-1',
      refund_payment_id: 'p',
      refund_payment_number: 'PAY-1',
    };
    expect(resultLinks(row).map((link) => link.label)).toEqual([
      'Credit note CN-1',
      'Refund PAY-1',
    ]);
    expect(
      endedBefore({
        raw_payload: {
          ended_before: [{ ...row, resolution: 'refund', reopen_reason: 'wrong price' }],
        },
      }),
    ).toEqual([
      {
        outcome: 'refund',
        documents: 'Credit note CN-1, Refund PAY-1',
        reopenedAt: '',
        reason: 'wrong price',
      },
    ]);
    expect(endedBefore({})).toEqual([]);
    expect(
      endedBefore({
        raw_payload: JSON.stringify({
          ended_before: [{ ...row, resolution: 'refund', reopen_reason: 'stringified' }],
        }),
      }),
    ).toEqual([
      {
        outcome: 'refund',
        documents: 'Credit note CN-1, Refund PAY-1',
        reopenedAt: '',
        reason: 'stringified',
      },
    ]);
    expect(requestItem({ id: 'i-empty', source_line: '' }).sourceLine).toBeNull();
    expect(requestItem({ id: 'i-neg', source_line: -1 }).sourceLine).toBeNull();
    expect(
      settleRequest(
        'r',
        true,
        { ...settle, outcome: 'refund', method: 'card', session: 's1' },
        [{ id: 's1', register_id: 'till' }],
      ),
    ).toEqual({
      payload: {
        id: 'r',
        outcome: 'refund',
        restocking_fee_percent: 10,
        refund_method: 'card',
      },
    });
  });

  it('says what still waits for approval', () => {
    expect(settledText({ refund_pending: true, adjustments: [{ pending: true }] })).toBe(
      'RMA request settled. The refund waits for approval. Taking the unsellable goods out of stock waits for approval',
    );
    expect(settledText({ already_settled: true })).toContain('already settled');
  });

  it('starts from the outcome of the return policy when it can be had', () => {
    const doc = { number: 'INV-1', lines: [], restocking_fee_percent: 0 };
    expect(
      suggestedOutcome({
        ...doc,
        outcomes: ['credit_note', 'replacement'],
        suggested_outcome: 'replace',
      }),
    ).toBe('replacement');
    expect(
      suggestedOutcome({ ...doc, outcomes: ['refund'], suggested_outcome: 'store_credit' }),
    ).toBeUndefined();
    expect(
      arrivedValue([
        { ...lamp, received: [{ quantity: 2, condition: 'new', disposition: 'restock' }] },
      ]),
    ).toBe(40);
  });
});

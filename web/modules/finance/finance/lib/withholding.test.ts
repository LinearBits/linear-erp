import { describe, expect, it } from 'vitest';
import {
  missesCertificate,
  NO_WITHHOLDING_EDITS,
  withholdingCsvRow,
  withholdingDraft,
  withholdingPayload,
  type PaymentWithholding,
  type WithholdingRow,
} from './withholding';

const answer: PaymentWithholding = {
  types: [
    { id: 'services', code: 'S', name: 'Services', rate: 3, minimum_amount: 0 },
    { id: 'goods', code: 'G', name: 'Goods', rate: 1, minimum_amount: 0 },
  ],
  withholding_type_id: 'services',
  withholding_base: 1000,
  withholding_amount: 30,
  net_amount: 1110,
  below_minimum: false,
};

describe('withholdingDraft', () => {
  it('shows what the server worked out', () => {
    expect(withholdingDraft(answer, NO_WITHHOLDING_EDITS, 1140, 2)).toEqual({
      typeId: 'services',
      base: '1000',
      tax: '30',
      net: 1110,
    });
  });

  it('follows the person: no tax, another base, another tax', () => {
    const edits = NO_WITHHOLDING_EDITS;
    expect(withholdingDraft(answer, { ...edits, typeId: '' }, 1140, 2).net).toBe(1140);
    expect(withholdingDraft(answer, { ...edits, base: '500' }, 1140, 2)).toMatchObject({
      tax: '15',
      net: 1125,
    });
    expect(withholdingDraft(answer, { ...edits, base: '500', tax: '15.5' }, 1140, 2)).toMatchObject(
      { tax: '15.5', net: 1124.5 },
    );
  });

  it('deducts nothing below the minimum, whatever type is picked', () => {
    const below = { ...answer, withholding_type_id: '', below_minimum: true };
    const picked = { ...NO_WITHHOLDING_EDITS, typeId: 'services' };
    expect(withholdingDraft(below, picked, 50, 2)).toMatchObject({ typeId: '', net: 50 });
  });

  it('waits for the server when another type is picked', () => {
    expect(
      withholdingDraft(answer, { ...NO_WITHHOLDING_EDITS, typeId: 'goods' }, 1140, 2),
    ).toMatchObject({ base: '', tax: '', net: 1140 });
  });
});

describe('withholdingPayload', () => {
  const draft = { typeId: 'services', base: '1000', tax: '30', net: 1110 };
  it('sends the tax, or nothing when there is none', () => {
    expect(withholdingPayload(draft, 1140)).toEqual({
      payload: {
        withholding_type_id: 'services',
        withholding_base: 1000,
        withholding_amount: 30,
      },
    });
    expect(withholdingPayload({ ...draft, typeId: '' }, 1140)).toEqual({ payload: {} });
    expect(withholdingPayload({ ...draft, tax: '0' }, 1140)).toEqual({ payload: {} });
  });

  it('names the field to fix', () => {
    expect(withholdingPayload({ ...draft, tax: '' }, 1140)).toMatchObject({
      field: 'withholding_amount',
    });
    expect(withholdingPayload({ ...draft, tax: '1140' }, 1140)).toMatchObject({
      field: 'withholding_amount',
    });
    expect(withholdingPayload({ ...draft, base: '1141' }, 1140)).toMatchObject({
      field: 'withholding_base',
    });
  });
});

it('exports a void as its own row and asks no certificate for it', () => {
  const row: WithholdingRow = {
    payment_id: 'p',
    payment_number: 'PAY-1',
    date: '2026-01-02',
    party_id: 's',
    party_name: 'Supplier',
    party_tax_id: '123',
    document_number: 'B-1',
    type_code: 'S',
    type_name: 'Services',
    rate: 3,
    base: -1000,
    withheld: -30,
    certificate_number: '',
    certificate_date: '',
    voided: true,
    reversal: true,
  };
  expect(withholdingCsvRow(row, 2).slice(6)).toEqual([
    3,
    '-1000.00',
    '-30.00',
    '',
    '',
    'Payment voided',
  ]);
  expect(missesCertificate(row)).toBe(false);
  expect(missesCertificate({ ...row, voided: false })).toBe(true);
});

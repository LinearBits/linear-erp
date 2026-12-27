import { describe, expect, it } from 'vitest';
import type { JournalHeader } from '../components/JournalParts';
import { ACCOUNT_SUBTYPES } from '../surfaces/ledgerSurfaces';
import { emptyLine, type JournalLineDraft } from './journalDraft';
import { JOURNAL_PRESETS } from './journalPresets';
import {
  describeJournalTemplate,
  journalTemplateElsewhere,
  journalTemplateValues,
  layJournalTemplate,
  redateJournal,
  type LaidJournalTemplate,
} from './journalTemplates';

const start: JournalHeader = {
  journal_date: '2026-06-15',
  description: '',
  reference_number: '',
  type: 'general',
};
const account = (id: string, account_subtype: string, is_active = true) => ({
  id,
  account_subtype,
  is_active,
});
const ACCOUNTS = [
  account('bank', 'cash'),
  account('till', 'cash'),
  account('prepaid', 'prepaid_expense'),
  account('closed', 'operating_expense', false),
  account('costs', 'operating_expense'),
];
const lay = (
  id: string,
  header = start,
  lines: readonly JournalLineDraft[] = [emptyLine(), emptyLine()],
  laid: LaidJournalTemplate | null = null,
) =>
  layJournalTemplate({
    id,
    values: JOURNAL_PRESETS.find((preset) => preset.id === id)!.payload,
    header,
    lines,
    start,
    laid,
    accounts: ACCOUNTS,
  });

describe('journals to start from', () => {
  it('have a debit and a credit, no amount, and name kinds of account that exist', () => {
    const subtypes = new Set(ACCOUNT_SUBTYPES.map((option) => option.value));
    for (const { id, payload } of JOURNAL_PRESETS) {
      const lines = payload['lines'] as { side: string; subtypes: string[] }[];
      expect(new Set(lines.map((line) => line.side)), id).toEqual(new Set(['debit', 'credit']));
      expect(
        lines.flatMap((line) => line.subtypes).filter((subtype) => !subtypes.has(subtype)),
        id,
      ).toEqual([]);
      const { header, lines: laid } = lay(id);
      expect(`${header.description}${JSON.stringify(laid)}`, id).not.toMatch(/@|\{\{/);
      expect(
        laid.every((line) => !line.debit && !line.credit),
        id,
      ).toBe(true);
    }
  });

  it('fill in an account only when the chart has one of its kind', () => {
    expect(lay('prepaid-amortization').lines.map((line) => line.account_id)).toEqual([
      'costs',
      'prepaid',
    ]);
    // Two cash accounts: the person says which.
    expect(lay('bank-fee-interest').lines[1]).toMatchObject({ account_id: '', side: 'credit' });
  });
});

describe('laying a journal template', () => {
  it('names the month the journal is booked in, also when its date changes after', () => {
    const { header, laid } = lay('accrued-expense', { ...start, journal_date: '2026-05-31' });
    expect(header).toMatchObject({
      journal_date: '2026-05-31',
      type: 'adjustment',
      description: 'Accrued expense for May 2026',
    });
    const moved = redateJournal({ ...header, journal_date: '2026-04-30' }, laid);
    expect(moved.header.description).toBe('Accrued expense for April 2026');
    const own = { ...header, description: 'Power bill', journal_date: '2026-04-30' };
    expect(redateJournal(own, laid).header.description).toBe('Power bill');
  });

  it('keeps typed lines and takes away the ones nobody touched', () => {
    const first = lay('accrued-expense');
    const [debit, credit] = first.lines;
    const second = lay(
      'move-cost',
      { ...first.header, description: 'Power bill' },
      [{ ...debit!, debit: '80' }, credit!],
      first.laid,
    );
    expect(second.header.description).toBe('Power bill');
    expect(second.laid.kept.map((field) => field.label)).toEqual(['Description']);
    expect(second.lines.map((line) => line.description)).toEqual([
      'Cost of the period, bill still to come',
      'Where it belongs',
      'Where it was booked',
    ]);
    const none = layJournalTemplate({
      id: null,
      values: null,
      header: first.header,
      lines: first.lines,
      start,
      laid: first.laid,
      accounts: ACCOUNTS,
    });
    expect(none.header).toEqual(start);
    expect(none.lines).toHaveLength(2);
    expect(none.lines.every((line) => !line.description)).toBe(true);
  });
});

describe('keeping a journal as a template', () => {
  const lines: JournalLineDraft[] = [
    { ...emptyLine(), account_id: 'costs', description: 'Cleaning', debit: '120' },
    { ...emptyLine(), account_id: 'bank', credit: '120' },
    emptyLine(),
  ];
  const values = journalTemplateValues(
    { ...start, description: 'Cleaning', reference_number: 'INV-4' },
    lines,
    '2026-06-15',
  )!;

  it('leaves the amounts, the date and the reference out until they are ticked', () => {
    const fields = describeJournalTemplate((id) => ({ costs: 'Costs', bank: 'Bank' })[id] ?? '')(
      values,
    );
    expect(fields.filter((field) => field.keep).map((field) => field.key)).toEqual([
      'type',
      'description',
      'lines',
    ]);
    expect(fields.filter((field) => !field.keep).map((field) => field.key)).toEqual([
      'reference_number',
      'amounts',
    ]);
    expect(fields.find((field) => field.key === 'lines')?.display).toBe('Costs, Bank');
    expect(journalTemplateValues(start, [emptyLine(), emptyLine()])).toBeNull();
  });

  it('names the month of the next journal when it started from a template that does', () => {
    const { header, lines: written, laid } = lay('accrued-expense');
    const [debit, credit] = written;
    const own = journalTemplateValues(
      header,
      [{ ...debit!, debit: '80' }, credit!],
      '2026-06-15',
      laid,
    )!;
    expect(own['description']).toBe('Accrued expense for {{@month}}');
    const moved = redateJournal({ ...header, journal_date: '2026-05-31' }, laid);
    expect(
      journalTemplateValues(moved.header, written, '2026-06-15', moved.laid)?.['description'],
    ).toBe('Accrued expense for {{@month}}');
    const typed = { ...header, description: 'Power bill' };
    expect(journalTemplateValues(typed, written, '2026-06-15', laid)?.['description']).toBe(
      'Power bill',
    );
  });

  it('still asks for the total and the months of a cost to spread', () => {
    const { header, lines: written, laid } = lay('spread-prepaid');
    const own = journalTemplateValues(header, written, '2026-06-15', laid)!;
    expect(own['spread']).toBe(true);
    expect(describeJournalTemplate(() => '')(own)).toContainEqual(
      expect.objectContaining({ key: 'spread', keep: true, value: true }),
    );
    const { laid: other } = lay('accrued-expense', start, written, laid);
    expect(journalTemplateValues(header, written, '2026-06-15', other)).not.toHaveProperty(
      'spread',
    );
  });

  it('leaves the accounts, cost centers and amounts of its company out in another', () => {
    const [first, second] = lines;
    const own = journalTemplateValues(
      { ...start, description: 'Cleaning' },
      [{ ...first!, cost_center_id: 'cc1' }, second!],
      '2026-06-15',
    )!;
    expect(journalTemplateElsewhere(own)).toEqual({
      type: 'general',
      description: 'Cleaning',
      lines: [{ memo: 'Cleaning', side: 'debit' }, { side: 'credit' }],
    });
    expect(journalTemplateElsewhere({ type: 'general', lines: [{ account: 'bank' }] })).toBeNull();
  });

  it('comes back with its sides, and with amounts only when they were kept', () => {
    const { amounts, ...rest } = values;
    const again = (payload: typeof values) =>
      layJournalTemplate({
        id: 'own',
        values: payload,
        header: start,
        lines: [emptyLine(), emptyLine()],
        start,
        laid: null,
        accounts: ACCOUNTS.filter((item) => item.id !== 'bank'),
      }).lines;
    expect(again(rest)).toMatchObject([
      { account_id: 'costs', debit: '', side: 'debit' },
      { account_id: '', credit: '', side: 'credit' },
    ]);
    expect(again({ ...rest, amounts })).toMatchObject([
      { debit: '120', credit: '' },
      { debit: '', credit: '120' },
    ]);
  });
});

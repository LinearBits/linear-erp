import { describe, expect, it } from 'vitest';
import type { ErpEntitySurface } from './entity';
import { applyTemplateValues, draftRecord, initialDraft } from './formDraft';
import {
  fieldPlaceholder,
  keepableValues,
  movingDay,
  movingWording,
  pickValues,
  recordFacts,
  resolveRecordValues,
  resolveStarterValues,
  templateKeepables,
} from './recordTemplates';

const TODAY = '2026-12-26';

const CONTRACT: ErpEntitySurface = {
  id: 'contracts',
  entity: 'Contract',
  title: 'Contracts',
  noun: 'Contract',
  resource: 'contracts',
  titleField: 'title',
  fields: [
    { key: 'title', label: 'Title', type: 'text', required: true },
    { key: 'contract_number', label: 'Number', type: 'text' },
    { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
    { key: 'project_id', label: 'Project', type: 'ref', refEntity: 'Project' },
    {
      key: 'billing',
      label: 'Billing',
      type: 'enum',
      options: [
        { value: 'monthly', label: 'Monthly' },
        { value: 'yearly', label: 'Yearly' },
      ],
    },
    { key: 'end_date', label: 'Ends', type: 'date' },
    { key: 'signed_on', label: 'Signed', type: 'date' },
    { key: 'kickoff', label: 'Kick-off', type: 'datetime' },
    { key: 'auto_renew', label: 'Renews', type: 'boolean' },
    { key: 'bank_iban', label: 'IBAN', type: 'text' },
    { key: 'notes', label: 'Notes', type: 'longtext' },
  ],
};

describe('moving values', () => {
  it('works out dates and names, also inside lists and longer text', () => {
    expect(
      resolveRecordValues(
        {
          end_date: '@today+30d',
          week: '@weekStart',
          title: 'Retainer {{@month}} for {{customer}}',
          milestones: [{ due: '@monthEnd' }, 'plain'],
          price: 12,
        },
        TODAY,
      ),
    ).toEqual({
      end_date: '2027-01-25',
      week: '2026-12-20',
      title: 'Retainer December 2026 for {{customer}}',
      milestones: [{ due: '2026-12-31' }, 'plain'],
      price: 12,
    });
  });

  it('sends a starter’s clock time as an instant', () => {
    const payload = { title: 'Review', kickoff: '@today+1dT09:00', end_date: '@today' };
    expect(resolveStarterValues(CONTRACT, { payload }, TODAY)).toEqual({
      title: 'Review',
      kickoff: new Date('2026-12-27T09:00').toISOString(),
      end_date: TODAY,
    });
  });

  it('keeps a date as a distance, and leaves a past one alone', () => {
    expect(movingDay(TODAY, TODAY)?.value).toBe('@today');
    expect(movingDay('2026-12-31', TODAY)?.value).toBe('@monthEnd');
    expect(movingDay('2027-01-25', TODAY)).toMatchObject({ value: '@today+30d', common: true });
    expect(movingDay('2027-01-12', TODAY)).toMatchObject({ value: '@today+17d', common: false });
    expect(movingDay('2026-11-02', TODAY)).toBeNull();
  });
});

describe('keeping a record as a template', () => {
  const record = {
    title: 'Retainer for Nile Foods',
    contract_number: 'C-104',
    customer_id: 'cus-1',
    project_id: 'prj-1',
    billing: 'monthly',
    end_date: '2027-01-25',
    signed_on: '2026-11-02',
    auto_renew: true,
    bank_iban: 'EG380019000500000000263180002',
    notes: '',
  };

  it('offers what repeats, unticks what is new each time and never offers bank details', () => {
    const values = keepableValues(CONTRACT, record, {
      today: TODAY,
      refLabels: new Map([['prj-1', 'Fit-out']]),
    });
    expect(Object.fromEntries(values.map((item) => [item.key, item.keep]))).toEqual({
      title: false,
      contract_number: false,
      customer_id: false,
      project_id: true,
      billing: true,
      end_date: true,
      signed_on: false,
      auto_renew: true,
    });
    expect(values.find((item) => item.key === 'end_date')?.display).toBe(
      '30 days after you use it',
    );
    expect(pickValues(values, ['billing', 'end_date'])).toEqual({
      billing: 'monthly',
      end_date: '@today+30d',
    });
  });

  it('leaves out what the form fills in by itself', () => {
    const values = keepableValues(CONTRACT, record, {
      today: TODAY,
      defaults: { billing: 'monthly' },
    });
    expect(values.map((item) => item.key)).not.toContain('billing');
  });

  it('describes a saved template for its card and for changing it', () => {
    const payload = { billing: 'yearly', end_date: '@today+30d', project_id: 'gone' };
    expect(recordFacts(CONTRACT, payload, { today: TODAY }).map((fact) => fact.key)).toEqual([
      'billing',
      'end_date',
    ]);
    expect(templateKeepables(CONTRACT, payload, { today: TODAY })).toContainEqual({
      key: 'end_date',
      label: 'Ends',
      display: '30 days after you use it',
      keep: true,
      value: '@today+30d',
    });
  });

  it('puts what every new record has after what sets the template apart', () => {
    const active = { key: 'active', label: 'Active', type: 'boolean', defaultValue: true } as const;
    const surface = { ...CONTRACT, fields: [active, ...CONTRACT.fields] };
    const facts = recordFacts(surface, { active: true, billing: 'monthly' }, { today: TODAY });
    expect(facts.map((fact) => fact.key)).toEqual(['billing', 'active']);
  });

  it('shows the date of a rule that is not a distance from today', () => {
    const shown = (end_date: string) =>
      templateKeepables(CONTRACT, { end_date }, { today: TODAY })[0]?.display;
    expect(shown('@monthStart+1m')).toMatch(/Jan/);
    expect(shown('@next:monday')).toMatch(/Dec/);
    expect(shown('@monthEnd')).toBe('End of the month you use it');
    expect(shown('@tomorrow')).toBe('The day after you use it');
  });
});

describe('laying a template over a form', () => {
  const fields = CONTRACT.fields;
  const initial = initialDraft(fields, null, null);

  it('keeps what was typed, says which, and clears the last template', () => {
    const typed = { ...initial, title: 'Nile Foods', billing: 'yearly' };
    const first = applyTemplateValues({
      fields,
      initial,
      base: initial,
      draft: typed,
      values: { billing: 'monthly', notes: 'Net 30' },
    });
    expect(first.draft).toMatchObject({ title: 'Nile Foods', billing: 'yearly', notes: 'Net 30' });
    expect(first.kept.map((field) => field.key)).toEqual(['billing']);

    const second = applyTemplateValues({
      fields,
      initial,
      base: first.base,
      draft: first.draft,
      values: { auto_renew: true },
    });
    expect(second.draft).toMatchObject({ title: 'Nile Foods', auto_renew: true, notes: '' });
    expect(second.kept).toEqual([]);
  });

  it('reads a draft as a record without the values it cannot read yet', () => {
    const json = { key: 'config', label: 'Config', type: 'json' as const };
    expect(
      draftRecord([...fields, json], { ...initial, title: ' Ana ', auto_renew: true, config: '{' }),
    ).toEqual({ title: 'Ana', auto_renew: true });
  });
});

describe('a template made from a form that started from one', () => {
  const values = {
    title: 'Rent for {{@month}}',
    end_date: '@monthEnd',
    signed_on: '@today+2d',
    kickoff: '@today+1dT10:00',
    notes: 'Paid by bank transfer',
  };
  const { fields } = CONTRACT;
  const initial = initialDraft(fields, null, null);
  const laid = applyTemplateValues({
    fields,
    initial,
    base: initial,
    draft: initial,
    values: resolveRecordValues(values),
  });
  const saved = (typed: Record<string, string>) => {
    const draft = { ...laid.draft, ...typed };
    return keepableValues(CONTRACT, draftRecord(fields, draft), {
      wording: movingWording(fields, values, laid.base, draft),
    }).map(({ key, value, keep }) => [key, value, keep]);
  };

  it('keeps the words and dates that move, ticked', () => {
    expect(saved({})).toEqual([
      ['title', 'Rent for {{@month}}', true],
      ['end_date', '@monthEnd', true],
      ['signed_on', '@today+2d', true],
      ['kickoff', '@today+1dT10:00', true],
      ['notes', 'Paid by bank transfer', true],
    ]);
  });

  it('keeps what was typed instead as it was typed', () => {
    const kept = saved({ title: 'Garage rent, spring', kickoff: '2031-03-04T09:00' });
    expect(kept).toContainEqual(['title', 'Garage rent, spring', false]);
    expect(kept).toContainEqual(['kickoff', new Date('2031-03-04T09:00').toISOString(), false]);
    expect(kept).toContainEqual(['end_date', '@monthEnd', true]);
  });

  it('keeps a moving date that is the form’s own date only today', () => {
    const wording = { end_date: '@monthEnd' };
    const defaults = { end_date: '2026-12-31' };
    const shown = keepableValues(CONTRACT, defaults, { today: '2026-12-31', defaults, wording });
    expect(shown).toMatchObject([
      { value: '@monthEnd', display: expect.stringMatching(/31/) as string, keep: true },
    ]);
  });
});

describe('placeholders', () => {
  it('works one out for text fields only', () => {
    expect(fieldPlaceholder({ key: 'email', label: 'Email', type: 'email' })).toBe(
      'name@example.com',
    );
    expect(fieldPlaceholder({ key: 'x', label: 'Phone', type: 'phone', placeholder: '010' })).toBe(
      '010',
    );
    expect(fieldPlaceholder({ key: 'price', label: 'Price', type: 'money' })).toBeUndefined();
  });
});

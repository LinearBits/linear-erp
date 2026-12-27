import { describe, expect, it } from 'vitest';
import {
  fits,
  plainText,
  referenceWords,
  textChoices,
  textParts,
  valueChoices,
} from './valueChoices';
import type { ReadableValues } from './valueChoices';

const VALUES: ReadableValues = {
  recordType: 'SalesOrder',
  startedFor: '',
  fields: [
    { name: 'id', label: 'ID', kind: 'text' },
    { name: 'order_number', label: 'Order number', kind: 'text' },
    { name: 'total', label: 'Total', kind: 'number' },
    { name: 'due_date', label: 'Due date', kind: 'date' },
    { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
    { name: 'lines', label: 'Lines', kind: 'data' },
  ],
  results: [
    {
      id: 'find-1',
      title: 'Find the customer',
      recordType: 'Customer',
      fields: [
        { name: 'record.id', label: 'ID', kind: 'text' },
        { name: 'record.credit_limit', label: 'Credit limit', kind: 'number' },
      ],
    },
    {
      id: 'table-1',
      title: 'Tier',
      recordType: '',
      fields: [{ name: 'output.tier', label: 'Tier' }],
    },
  ],
};
const labels = (target?: Parameters<typeof valueChoices>[1]) =>
  valueChoices(VALUES, target).map((choice) => choice.label);

describe('valueChoices', () => {
  it('offers only what can stand for a value of that kind', () => {
    expect(labels({ kind: 'number' })).toEqual(['Total', 'Credit limit', 'Tier']);
    expect(labels({ kind: 'datetime' })).toEqual(['Due date', 'Tier']);
    expect(labels({ kind: 'text' })).not.toContain('Lines');
    expect(
      fits(
        { name: 'a', label: 'A', kind: 'record', record: 'Vendor' },
        { kind: 'record', record: 'Customer' },
      ),
    ).toBe(false);
  });

  it('offers a record whose type nobody told wherever a record is asked for', () => {
    const some = { name: 'a', label: 'A', kind: 'record' } as const;
    expect(fits(some, { kind: 'record', record: 'Customer' })).toBe(true);
    expect(fits({ ...some, record: 'Vendor' }, { kind: 'record' })).toBe(true);
  });

  it('offers the record a run is started for where it can stand', () => {
    const started: ReadableValues = {
      recordType: '',
      fields: [],
      startedFor: 'Invoice',
      results: [],
    };
    const offered = (target?: Parameters<typeof valueChoices>[1]) =>
      valueChoices(started, target).map(({ value, label }) => [value, label]);
    const itself = [['{{env.entityId}}', 'The invoice it is started for']];
    const named = [['{{env.entityName}}', 'Name or number of the invoice']];
    expect(offered({ kind: 'record', record: 'Invoice' })).toEqual(itself);
    expect(offered({ kind: 'record' })).toEqual(itself);
    expect(offered({ kind: 'record', record: 'Customer' })).toEqual([]);
    expect(offered({ kind: 'text' })).toEqual(named);
    expect(offered()).toEqual(named);
    expect(offered({ kind: 'number' })).toEqual([]);
    expect(valueChoices({ ...started, startedFor: '' })).toEqual([]);
  });

  it('offers a record itself where one of its type is asked for', () => {
    expect(labels({ kind: 'record', record: 'SalesOrder' })).toEqual(['This sales order', 'Tier']);
    // The server does not spell every type the same way everywhere.
    expect(labels({ kind: 'record', record: 'salesorder' })).toEqual(['This sales order', 'Tier']);
    expect(labels({ kind: 'record', record: 'customer' })).toContain('Customer');
    expect(valueChoices(VALUES, { kind: 'record', record: 'Customer' })[1]).toEqual({
      value: '{{node["find-1"].outputs.record.id}}',
      label: 'The customer itself',
      group: 'Find the customer',
    });
  });

  it('writes a choice as the template a step stores', () => {
    expect(valueChoices(VALUES, { kind: 'number' }).map((choice) => choice.value)).toEqual([
      '{{entity.total}}',
      '{{node["find-1"].outputs.record.credit_limit}}',
      '{{node["table-1"].outputs.output.tier}}',
    ]);
  });
});

describe('texts', () => {
  it('offers the name every record has, and who started the run', () => {
    const choices = textChoices(VALUES);
    expect(choices[0]).toEqual({
      value: '{{entity.name}}',
      label: 'Name or number',
      group: 'Sales order',
    });
    expect(choices.map((choice) => choice.value)).toContain('{{user.name}}');
    const values = (of: Partial<ReadableValues>) =>
      textChoices({ ...VALUES, results: [], ...of }).map((choice) => choice.value);
    expect(values({ recordType: '', fields: [] })).not.toContain('{{entity.name}}');
    // A record with a field of that name offers it once, by the label of the field.
    const own = values({ fields: [{ name: 'name', label: 'Name', kind: 'text' }] });
    expect(own.filter((value) => value === '{{entity.name}}')).toHaveLength(1);
  });

  it('says that a field which points at a record only gives its id', () => {
    expect(textChoices(VALUES).map((choice) => choice.label)).toContain('Customer (id)');
    expect(labels({ kind: 'record', record: 'Customer' })).toContain('Customer');
    expect(textParts('For {{entity.customer_id}}', VALUES)).toEqual([
      { text: 'For ', filled: false },
      { text: 'Customer (id)', filled: true },
    ]);
  });

  it('reads a text with the names of its fields', () => {
    expect(
      textParts(
        'Order {{ entity.order_number }} over {{node["find-1"].outputs.record.credit_limit}}, {{user.name}} {{upper(entity.x)}}',
        VALUES,
      ),
    ).toEqual([
      { text: 'Order ', filled: false },
      { text: 'Order number', filled: true },
      { text: ' over ', filled: false },
      { text: 'Credit limit (Find the customer)', filled: true },
      { text: ', ', filled: false },
      { text: 'Name of the person who started it', filled: true },
      { text: ' ', filled: false },
      { text: '{{upper(entity.x)}}', filled: true },
    ]);
    expect(referenceWords({ from: 'today', days: 0 }, VALUES)).toBe('Today’s date');
  });

  it('reads a text in one line where the fields are not known', () => {
    expect(plainText('Approve {{entity.order_number}} for {{user.name}} {{upper(entity.x)}}')).toBe(
      'Approve ‹Order number› for ‹Name of the person who started it› …',
    );
  });
});

import { UsersIcon } from 'lucide-react';
import { describe, expect, it } from 'vitest';
import { defineEntitySurface, type ErpEntitySurface } from './entity';
import {
  boardField,
  boardMovesByEdit,
  cardFields,
  columnTotals,
  duplicateSeed,
  filterableFields,
  filterValueLabel,
  readFilters,
  relatedSurfaces,
  relativeTime,
  summableFields,
} from './entityViews';
import { defineModule } from '@linearbits/sdk';

const tickets: ErpEntitySurface = defineEntitySurface({
  id: 'tickets',
  entity: 'Ticket',
  title: 'Tickets',
  noun: 'Ticket',
  resource: 'tickets',
  allowEdit: true,
  statusTabs: ['open', 'closed'],
  fields: [
    { key: 'subject', label: 'Subject', type: 'text' },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      options: [
        { value: 'open', label: 'Open' },
        { value: 'closed', label: 'Closed' },
      ],
    },
    {
      key: 'priority',
      label: 'Priority',
      type: 'enum',
      options: [
        { value: 'low', label: 'Low' },
        { value: 'high', label: 'High', tone: 'bad' },
      ],
    },
    { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
    {
      key: 'channel',
      label: 'Channel',
      type: 'enum',
      options: [{ value: 'email', label: 'Email' }],
    },
    { key: 'ticket_number', label: 'Number', type: 'text' },
    { key: 'hours', label: 'Hours', type: 'number' },
  ],
});

describe('entity list filters', () => {
  it('offers indexed enum and ref fields, leaving status to the tabs', () => {
    expect(filterableFields(tickets).map((f) => f.key)).toEqual(['priority', 'customer_id']);
  });

  it('keeps only valid values from the URL', () => {
    const fields = filterableFields(tickets);
    const params = new URLSearchParams('f.priority=high&f.customer_id=c1&f.channel=email&f.x=1');
    expect(readFilters(params, fields)).toEqual({ priority: 'high', customer_id: 'c1' });
    expect(readFilters(new URLSearchParams('f.priority=urgent'), fields)).toEqual({});
  });

  it('labels enum and boolean values', () => {
    const priority = tickets.fields.find((f) => f.key === 'priority')!;
    expect(filterValueLabel(priority, 'high')).toBe('High');
    expect(filterValueLabel({ key: 'is_active', label: 'Active', type: 'boolean' }, false)).toBe(
      'No',
    );
  });
});

describe('page totals', () => {
  const fields = [
    { key: 'amount', label: 'Amount', type: 'money' as const },
    { key: 'quantity', label: 'Qty', type: 'integer' as const },
    { key: 'fiscal_year', label: 'Year', type: 'integer' as const },
    { key: 'tax_rate', label: 'Rate', type: 'number' as const },
  ];

  it('sums money per currency and plain quantities, not years or rates', () => {
    expect(summableFields(fields).map((f) => f.key)).toEqual(['amount', 'quantity']);
    const perRow = [
      { key: 'upper_limit', label: 'Up to', type: 'money' as const },
      { key: 'unit_price', label: 'Price', type: 'money' as const },
      { key: 'salary_min', label: 'From', type: 'money' as const },
      { key: 'conversion_factor', label: 'Factor', type: 'number' as const },
      { key: 'renewal_months', label: 'Renew every', type: 'integer' as const },
      { key: 'trial_days', label: 'Trial', type: 'integer' as const },
      { key: 'lead_time_days', label: 'Lead time', type: 'integer' as const },
      { key: 'price_total', label: 'Total', type: 'money' as const },
    ];
    expect(summableFields(perRow).map((f) => f.key)).toEqual(['price_total']);
    const adding = [
      { key: 'days', label: 'Working days', type: 'number' as const },
      { key: 'used_days', label: 'Used', type: 'number' as const },
      { key: 'party_size', label: 'Covers', type: 'integer' as const },
      { key: 'usage_count', label: 'Uses', type: 'integer' as const },
      { key: 'employee_count', label: 'Employees', type: 'integer' as const },
    ];
    expect(summableFields(adding).map((f) => f.key)).toEqual(adding.map((f) => f.key));
    const totals = columnTotals(fields, [
      { amount: '10.10', currency: 'EGP', quantity: 2 },
      { amount: 5, currency: 'USD', quantity: '3' },
      { amount: 0.2, currency: 'EGP', quantity: null },
    ]);
    expect(totals).toEqual([
      {
        key: 'amount',
        sums: [
          { currency: 'EGP', value: expect.closeTo(10.3, 10) },
          { currency: 'USD', value: 5 },
        ],
      },
      { key: 'quantity', sums: [{ currency: '', value: 5 }] },
    ]);
  });

  it('skips columns with no numbers on the page', () => {
    expect(columnTotals(fields, [{ amount: null }])).toEqual([]);
  });

  it('keeps fractional amounts and merges omitted currency into the workspace currency', () => {
    expect(
      columnTotals(fields, [{ amount: 0.333, currency: 'kwd' }, { amount: 0.334 }], 'KWD'),
    ).toEqual([{ key: 'amount', sums: [{ currency: 'KWD', value: expect.closeTo(0.667, 10) }] }]);
  });
});

describe('board view', () => {
  it('groups by the status enum and moves by edit only when the form owns it', () => {
    expect(boardField(tickets)?.key).toBe('status');
    expect(boardMovesByEdit(tickets)).toBe(true);
    const locked = {
      ...tickets,
      fields: tickets.fields.map((f) => (f.key === 'status' ? { ...f, readOnly: true } : f)),
    };
    expect(boardMovesByEdit(locked)).toBe(false);
  });

  it('shows money, refs and dates first on cards', () => {
    expect(cardFields(tickets, 2).map((f) => f.key)).toEqual(['customer_id', 'priority']);
  });
});

describe('related records', () => {
  it('finds screens whose indexed ref points at an entity', () => {
    const support = defineModule({
      id: 'support',
      suite: 'crm-ops',
      title: 'Support',
      description: '',
      icon: UsersIcon,
      category: 'Customers',
      entities: [tickets],
    });
    const related = relatedSurfaces('Customer', [support]);
    expect(related.map((r) => `${r.surface.id}.${r.field.key}`)).toEqual(['tickets.customer_id']);
    expect(relatedSurfaces('Employee', [support])).toEqual([]);
  });
});

describe('duplicate', () => {
  it('copies form values, marks the title, and blanks unique identifiers', () => {
    expect(
      duplicateSeed(tickets, {
        id: 't1',
        subject: 'Broken till',
        priority: 'high',
        ticket_number: 'TKT-9',
        hours: 2,
      }),
    ).toEqual({ subject: 'Broken till (copy)', priority: 'high', hours: 2 });
  });
});

describe('relative time', () => {
  const now = Date.parse('2026-11-28T12:00:00Z');
  it('speaks in hours and days within a week, null beyond', () => {
    expect(relativeTime('2026-11-28T11:59:30Z', now)).toBe('just now');
    expect(relativeTime('2026-11-28T09:00:00Z', now)).toMatch(/3/);
    expect(relativeTime('2026-11-30T12:00:00Z', now)).toMatch(/2/);
    expect(relativeTime('2026-10-01T12:00:00Z', now)).toBeNull();
    expect(relativeTime('nope', now)).toBeNull();
  });

  it('words the relative time in a given language', () => {
    const now = Date.parse('2026-11-28T12:00:00Z');
    const arabic = new Intl.RelativeTimeFormat('ar', { numeric: 'auto', style: 'short' });
    expect(relativeTime('2026-11-28T09:00:00Z', now, 'ar')).toBe(arabic.format(-3, 'hour'));
    expect(relativeTime('2026-11-28T11:59:30Z', now, 'ar')).toBe(arabic.format(0, 'second'));
    expect(relativeTime('2026-11-28T11:59:30Z', now, 'en-GB')).toBe('just now');
    expect(relativeTime('2026-11-28T09:00:00Z', now, 'en-GB')).toBe(
      new Intl.RelativeTimeFormat('en-GB', { numeric: 'auto', style: 'short' }).format(-3, 'hour'),
    );
    expect(relativeTime('2026-11-28T09:00:00Z', now, 'not a locale')).toBe(
      relativeTime('2026-11-28T09:00:00Z', now),
    );
    expect(relativeTime('2026-10-01T12:00:00Z', now, 'ar')).toBeNull();
  });
});

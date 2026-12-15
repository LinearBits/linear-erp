/**
 * @vitest-environment happy-dom
 */
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { dayLongLabel } from '@erp/kit/days';
import { formatFieldValue, type ErpEntityField } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import { formatDate, formatDateTime } from '@erp/kit/format';
import { MemoryRouter } from 'react-router-dom';
import { FieldValue } from './FieldValue';
import { Timestamp } from './Timestamp';

afterEach(cleanup);

const due: ErpEntityField = { key: 'due_date', label: 'Due', type: 'date' };
const context = { refLabels: new Map<string, string>(), fallbackCurrency: undefined };

describe('FieldValue', () => {
  it('shows a date field’s written calendar day, with no time of day in its tooltip', () => {
    const record = { due_date: '2026-11-30T00:00:00Z' };
    const { container } = render(<FieldValue field={due} record={record} context={context} />);
    const time = container.querySelector('time');
    expect(time?.getAttribute('dateTime')).toBe('2026-11-30');
    expect(time?.textContent).toBe(formatDate('2026-11-30'));
    expect(time?.getAttribute('title')).toBe(dayLongLabel('2026-11-30'));
    expect(formatFieldValue(due, record)).toBe(formatDate('2026-11-30'));
  });

  it('shows when something happened as relative time and a planned time on the clock', () => {
    const record = { approved_at: '2026-11-30T09:00:00Z', shift_start: '2026-12-30T09:00:00Z' };
    const approved: ErpEntityField = { key: 'approved_at', label: 'Approved', type: 'datetime' };
    const start: ErpEntityField = { key: 'shift_start', label: 'Starts', type: 'datetime' };
    const past = render(<FieldValue field={approved} record={record} context={context} />);
    const relative = render(<Timestamp value={record.approved_at} show="relative" />);
    expect(past.container.textContent).toBe(relative.container.textContent);
    const planned = render(<FieldValue field={start} record={record} context={context} />);
    expect(planned.container.textContent).toBe(formatDateTime('2026-12-30T09:00:00Z'));
  });

  it('keeps the digits of a fraction below one', () => {
    const factor: ErpEntityField = { key: 'conversion_factor', label: 'Factor', type: 'number' };
    expect(formatFieldValue(factor, { conversion_factor: 0.001 })).toBe((0.001).toLocaleString());
    expect(formatFieldValue(factor, { conversion_factor: 12.3456 })).toBe((12.35).toLocaleString());
  });
});

describe('FieldValue links', () => {
  it('shows a field that declares a link as that link, and its value where none applies', () => {
    const target = withFieldLink<ErpEntityField>(
      { key: 'entity_id', label: 'Record', type: 'text' },
      (record) =>
        record['entity_type'] === 'expense'
          ? { to: '/erp/x?record=1', label: 'Open the expense' }
          : null,
    );
    const linked = render(
      <MemoryRouter>
        <FieldValue
          field={target}
          record={{ entity_type: 'expense', entity_id: '1' }}
          context={context}
        />
      </MemoryRouter>,
    );
    const link = linked.getByRole('link', { name: 'Open the expense' });
    expect(link.getAttribute('href')).toBe('/erp/x?record=1');
    linked.unmount();
    const plain = render(
      <FieldValue
        field={target}
        record={{ entity_type: 'other', entity_id: 'abc' }}
        context={context}
      />,
    );
    expect(plain.container.textContent).toBe('abc');
  });
});

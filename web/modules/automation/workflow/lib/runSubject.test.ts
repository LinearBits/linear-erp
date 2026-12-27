import { describe, expect, it } from 'vitest';
import { hasEventOnlyValues, subjectOf, testStart } from './runSubject';

const ORDER = { id: 'so-1', order_number: 'SO-1', status: 'draft', total: 120 };

describe('the record a run is about', () => {
  it('is the kind the start names, or the one a person starts it for', () => {
    expect(subjectOf({ event: 'entity.created', entityType: 'SalesOrder' }, '')).toBe('SalesOrder');
    expect(subjectOf({ event: 'invoice.paid' }, '')).toBe('Invoice');
    expect(subjectOf({ event: 'manual' }, 'Customer')).toBe('Customer');
    expect(subjectOf({ event: 'cron.custom' }, 'Customer')).toBe('');
  });

  it('hands a test run the event with the record as it is stored', () => {
    expect(
      testStart({ event: 'entity.created', entityType: 'SalesOrder' }, 'SalesOrder', {
        ...ORDER,
        'custom_fields.color': 'red',
      }),
    ).toEqual({
      parameters: {
        _test_trigger: {
          kind: 'erp_event',
          eventType: 'entity.created',
          entityId: 'so-1',
          payload: { ...ORDER, custom_fields: { color: 'red' }, entity_type: 'SalesOrder' },
        },
      },
    });
  });

  it('moves the record to the status the workflow waits for', () => {
    const start = {
      event: 'entity.status_changed',
      entityType: 'SalesOrder',
      toStatus: 'confirmed',
    };
    expect(testStart(start, 'SalesOrder', ORDER)).toMatchObject({
      parameters: {
        _test_trigger: {
          payload: { status: 'confirmed', new_status: 'confirmed', old_status: 'draft' },
        },
      },
    });
  });

  it('names only the record when a person would start it', () => {
    expect(testStart({ event: 'manual' }, 'SalesOrder', ORDER)).toEqual({
      entityType: 'SalesOrder',
      entityId: 'so-1',
    });
  });

  it('knows the events that carry values of their own', () => {
    expect(hasEventOnlyValues({ event: 'invoice.paid' })).toBe(true);
    expect(hasEventOnlyValues({ event: 'stock_count.submitted' })).toBe(true);
    expect(hasEventOnlyValues({ event: 'entity.created' })).toBe(false);
    // The test sends the status before the move too.
    expect(hasEventOnlyValues({ event: 'entity.status_changed' })).toBe(false);
  });
});

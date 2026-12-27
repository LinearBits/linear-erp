import { describe, expect, it } from 'vitest';
import { recordTypeOfWorkflow, taggedEntities, withRecordType } from './recordTags';

describe('the records a workflow is linked to', () => {
  it('keeps one kind of record, and every other tag', () => {
    const tags = ['finance', 'entity:SalesOrder', 'entity:Customer:c-1'];
    expect(taggedEntities(tags)).toEqual(['SalesOrder', 'Customer']);
    expect(withRecordType(tags, 'Invoice')).toEqual([
      'finance',
      'entity:Customer:c-1',
      'entity:Invoice',
    ]);
    expect(withRecordType(tags, '')).toEqual(['finance', 'entity:Customer:c-1']);
  });

  it('reads the kind from the start before the tags', () => {
    const about = (trigger: string, triggerEntityType = '', tags: string[] = []) =>
      recordTypeOfWorkflow({ trigger, triggerEntityType, tags });
    expect(about('invoice.paid', '', ['entity:Customer'])).toBe('Invoice');
    expect(about('entity.created', 'Lead')).toBe('Lead');
    expect(about('manual', '', ['entity:SalesOrder'])).toBe('SalesOrder');
    expect(about('scheduled')).toBe('');
  });
});

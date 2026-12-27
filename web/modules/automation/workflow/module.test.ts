import { describe, expect, it } from 'vitest';
import { approvedRecord } from '@erp/components/automationIndex';
import workflow from './module';

const table = (id: string) => {
  const found = workflow.entities?.find((entity) => entity.id === id);
  if (!found) throw new Error(`No table ${id}`);
  return found;
};

describe('the workflow entries of the menu', () => {
  it('has the page of what acts on every record, for whoever may see workflows', () => {
    expect(workflow.pages?.find((page) => page.path === 'connections')).toMatchObject({
      title: 'Connections',
      permission: 'workflows:view',
    });
  });

  it('knows the record of everything a chain can approve, so Connections shows the chain with it', () => {
    const approves = table('approval-chains').fields.find(({ key }) => key === 'record_type');
    const kinds = approves?.options?.map(({ value }) => value) ?? [];
    expect(kinds).toContain('purchase_order');
    expect(kinds.filter((kind) => !approvedRecord(kind))).toEqual([]);
  });

  // Saving a workflow or installing a library template makes these; a form would ask for the stored graph.
  it.each(['workflow-templates', 'tenant-workflow-templates'])(
    'lists %s without a form to write one by hand',
    (id) => {
      const { allowCreate, allowEdit, fields } = table(id);
      expect([allowCreate, allowEdit]).not.toContain(true);
      expect(fields.filter((field) => field.type === 'json')).toEqual([]);
      expect(fields.map((field) => field.label)).not.toContain('Key');
    },
  );
});

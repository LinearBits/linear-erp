/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import type { PlatformModule } from '@linearbits/sdk';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpRegistryContext } from '@erp/components/registryContext';
import { DEFAULT_WIDGET_SPEC, type WidgetSpec } from '../lib/widgetSpec';
import { WidgetSourceFields } from './WidgetSourceFields';

afterEach(cleanup);

const modules = [
  {
    id: 'pos',
    entities: [
      {
        entity: 'Sale',
        fields: [
          { key: 'sale_number', label: 'Sale', type: 'text' },
          { key: 'sale_date', label: 'Date', type: 'datetime' },
          { key: 'total', label: 'Total', type: 'money' },
          { key: 'tax', label: 'Tax', type: 'money' },
          {
            key: 'status',
            label: 'Status',
            type: 'enum',
            options: [
              { value: 'cancelled', label: 'Cancelled' },
              { value: 'completed', label: 'Completed' },
            ],
          },
        ],
      },
    ],
  },
] as unknown as readonly PlatformModule[];

function show(widgetType: string, spec: Partial<WidgetSpec> = {}) {
  const onChange = vi.fn();
  const wrap = ({ children }: { readonly children: ReactNode }) => (
    <ErpRegistryContext.Provider value={{ modules, enabledModules: undefined, can: () => true }}>
      {children}
    </ErpRegistryContext.Provider>
  );
  render(
    <WidgetSourceFields
      widgetType={widgetType}
      spec={{ ...DEFAULT_WIDGET_SPEC, ...spec }}
      onChange={onChange}
    />,
    { wrapper: wrap },
  );
  return onChange;
}

const labels = (name: string) =>
  [...screen.getByLabelText<HTMLSelectElement>(name).options].map((option) => option.text);

describe('WidgetSourceFields', () => {
  it('offers the figures the records have, by the names their lists use', () => {
    const onChange = show('kpi-metric');
    expect(labels('Figure to add up or average')).toEqual(['Total', 'Tax']);
    expect(screen.queryByLabelText('Date of each point')).toBeNull();
    fireEvent.change(screen.getByLabelText('Figure to add up or average'), {
      target: { value: 'tax' },
    });
    expect(onChange).toHaveBeenCalledWith('field', 'tax');
  });

  it('asks for no figure when it only counts records', () => {
    show('kpi-metric', { agg: 'count' });
    expect(screen.queryByLabelText('Figure to add up or average')).toBeNull();
  });

  it('asks a chart for its date, and keeps a saved field the records no longer list', () => {
    show('chart-timeseries', { dateField: 'closed_on' });
    expect(labels('Date of each point')).toEqual(['Date', 'Created', 'Closed on']);
    expect(screen.getByLabelText<HTMLSelectElement>('Date of each point').value).toBe('closed_on');
  });

  it('picks up to five columns for a list', () => {
    const onChange = show('entity-list', { columns: 'a,b,c,total' });
    const columns = within(screen.getByRole('group', { name: 'Columns' }));
    expect(columns.getByLabelText<HTMLInputElement>('Total').checked).toBe(true);
    fireEvent.click(columns.getByLabelText('Status'));
    expect(onChange).toHaveBeenCalledWith('columns', 'a,b,c,total,status');
    cleanup();
    show('entity-list', { columns: 'a,b,c,d,total' });
    expect(screen.getByLabelText<HTMLInputElement>('Status').disabled).toBe(true);
    expect(screen.getByLabelText<HTMLInputElement>('Total').disabled).toBe(false);
  });

  it('picks the name, status and values an alert list looks for', () => {
    const onChange = show('alert-list', { alertValues: 'cancelled' });
    fireEvent.change(screen.getByLabelText('Name of each row'), {
      target: { value: 'sale_number' },
    });
    expect(onChange).toHaveBeenCalledWith('titleField', 'sale_number');
    expect(labels('Status to check')).toEqual(['Status']);
    const values = within(screen.getByRole('group', { name: 'List records that are' }));
    fireEvent.click(values.getByLabelText('Completed'));
    expect(onChange).toHaveBeenCalledWith('alertValues', 'cancelled,completed');
  });

  it('groups a breakdown by any plain field, by status when nothing is picked', () => {
    const onChange = show('pivot-chart');
    expect(labels('Break down by')).toEqual(['Status', 'Sale']);
    fireEvent.change(screen.getByLabelText('Break down by'), { target: { value: 'sale_number' } });
    expect(onChange).toHaveBeenCalledWith('groupBy', 'sale_number');
    cleanup();
    show('kpi-metric');
    expect(screen.queryByLabelText('Break down by')).toBeNull();
  });

  it('limits the records to one kind', () => {
    const onChange = show('kpi-metric', { onlyField: 'status' });
    fireEvent.change(screen.getByLabelText('Which one'), { target: { value: 'completed' } });
    expect(onChange).toHaveBeenCalledWith('onlyValue', 'completed');
    fireEvent.change(screen.getByLabelText('Limit to one kind, by'), { target: { value: '' } });
    expect(onChange).toHaveBeenCalledWith('onlyField', undefined);
    expect(onChange).toHaveBeenCalledWith('onlyValue', undefined);
  });
});

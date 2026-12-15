/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_WIDGET_SPEC } from '../lib/widgetSpec';
import { WidgetSourceFields } from './WidgetSourceFields';

afterEach(cleanup);

describe('WidgetSourceFields', () => {
  it('asks for the fields each widget type needs', () => {
    const { rerender } = render(
      <WidgetSourceFields widgetType="kpi-metric" spec={DEFAULT_WIDGET_SPEC} onChange={vi.fn()} />,
    );
    expect(screen.getByRole('group', { name: 'Data source configuration' })).toBeTruthy();
    expect(screen.queryByLabelText('Date field')).toBeNull();

    rerender(
      <WidgetSourceFields
        widgetType="chart-timeseries"
        spec={DEFAULT_WIDGET_SPEC}
        onChange={vi.fn()}
      />,
    );
    expect(screen.getByLabelText('Date field')).toBeTruthy();
    expect(screen.queryByLabelText('Chart style')).toBeNull();

    rerender(
      <WidgetSourceFields widgetType="alert-list" spec={DEFAULT_WIDGET_SPEC} onChange={vi.fn()} />,
    );
    expect(screen.getByLabelText('Status field')).toBeTruthy();
    expect(screen.getByLabelText('Alert values (comma separated)')).toBeTruthy();
  });

  it('asks an alert list for the field its rows are named by', () => {
    const onChange = vi.fn();
    render(
      <WidgetSourceFields widgetType="alert-list" spec={DEFAULT_WIDGET_SPEC} onChange={onChange} />,
    );
    fireEvent.change(screen.getByLabelText('Title field'), {
      target: { value: 'po_number' },
    });
    expect(onChange).toHaveBeenCalledWith('titleField', 'po_number');
  });

  it('reports each change by its spec key', () => {
    const onChange = vi.fn();
    render(
      <WidgetSourceFields
        widgetType="entity-list"
        spec={DEFAULT_WIDGET_SPEC}
        onChange={onChange}
      />,
    );
    fireEvent.change(screen.getByLabelText('Aggregation'), {
      target: { value: 'avg' },
    });
    fireEvent.change(screen.getByLabelText('Columns (comma separated)'), {
      target: { value: 'name,status' },
    });
    expect(onChange).toHaveBeenCalledWith('agg', 'avg');
    expect(onChange).toHaveBeenCalledWith('columns', 'name,status');
  });
});

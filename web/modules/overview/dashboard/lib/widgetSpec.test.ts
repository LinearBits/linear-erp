import { describe, expect, it } from 'vitest';
import { designerPath, widgetBuilderPath, type WidgetInstanceRecord } from './dashboardDesigner';
import {
  buildWidgetConfig,
  DEFAULT_WIDGET_SPEC,
  defaultDateField,
  draftFromInstance,
  newWidgetDraft,
  sameDraft,
  specFromConfig,
  splitList,
  withEntity,
} from './widgetSpec';

describe('widget builder spec', () => {
  it('splits comma lists, dropping blanks', () => {
    expect(splitList(' a, b,,c ,')).toEqual(['a', 'b', 'c']);
    expect(splitList('')).toEqual([]);
  });

  it('builds the config each widget type saves', () => {
    const spec = {
      ...DEFAULT_WIDGET_SPEC,
      columns: 'number, total',
      alertValues: 'overdue,',
    };
    expect(buildWidgetConfig('kpi-metric', spec)).toEqual({
      entity: 'Sale',
      field: 'total',
      agg: 'sum',
      period: '30d',
    });
    expect(buildWidgetConfig('kpi-metric', { ...spec, agg: 'count' })).toMatchObject({
      field: '__count__',
      agg: 'count',
    });
    expect(buildWidgetConfig('chart-timeseries', spec)).toEqual({
      entity: 'Sale',
      dateField: 'sale_date',
      valueField: 'total',
      agg: 'sum',
      period: '30d',
    });
    expect(buildWidgetConfig('entity-list', spec)).toEqual({
      entity: 'Sale',
      columns: ['number', 'total'],
      limit: 10,
      sort: '-created_at',
    });
    expect(buildWidgetConfig('alert-list', spec)).toEqual({
      entity: 'Sale',
      statusField: 'status',
      titleField: 'invoice_number',
      alert_values: ['overdue'],
      limit: 10,
    });
    expect(buildWidgetConfig('kpi-grid', spec)).toMatchObject({
      metrics: [
        { label: 'Total', format: 'currency' },
        { label: 'Records', format: 'number' },
      ],
    });
    expect(buildWidgetConfig('quick-links', spec)).toEqual({
      links: [{ label: 'Reports hub', page: 'Reports' }],
    });
    expect(buildWidgetConfig('nav-cards', { ...spec, navPageKey: 'Advisors' })).toEqual({
      cards: [{ label: 'Advisors', page: 'Advisors', description: 'Open Advisors' }],
    });
  });

  it('falls back to the first page option for an unknown destination', () => {
    expect(
      buildWidgetConfig('quick-links', {
        ...DEFAULT_WIDGET_SPEC,
        navPageKey: 'Nope',
      }),
    ).toEqual({ links: [{ label: 'Dashboard overview', page: 'Dashboard' }] });
  });

  it('reads a saved config back into the form', () => {
    expect(
      specFromConfig({
        entity: 'Invoice',
        value_field: 'amount_due',
        agg: 'avg',
        date_field: 'issued_at',
        period: '90d',
        chart_type: 'line',
        columns: ['number', 'status'],
        status_field: 'state',
        alert_values: ['late'],
      }),
    ).toEqual({
      entity: 'Invoice',
      field: 'amount_due',
      agg: 'avg',
      dateField: 'issued_at',
      period: '90d',
      columns: 'number,status',
      titleField: 'invoice_number',
      statusField: 'state',
      alertValues: 'late',
      navPageKey: 'Reports',
    });
    expect(specFromConfig({ cards: [{ page: 'Invoices' }] }).navPageKey).toBe('Invoices');
    expect(specFromConfig({ entity: 7, links: 'x' })).toEqual(DEFAULT_WIDGET_SPEC);
  });

  it('round-trips every form field through the saved config', () => {
    const spec = {
      ...DEFAULT_WIDGET_SPEC,
      entity: 'Payment',
      field: 'amount',
      period: '7d',
    };
    expect(specFromConfig(buildWidgetConfig('chart-timeseries', spec))).toEqual(spec);
  });

  it('names an alert list’s status and title in the keys the widget query reads', () => {
    const spec = {
      ...withEntity(DEFAULT_WIDGET_SPEC, 'Invoice'),
      statusField: 'payment_status',
      titleField: ' invoice_number ',
    };
    const saved = buildWidgetConfig('alert-list', spec);
    expect(saved).toMatchObject({
      statusField: 'payment_status',
      titleField: 'invoice_number',
    });
    expect(saved).not.toHaveProperty('status_field');
    expect(specFromConfig(saved)).toEqual({
      ...spec,
      titleField: 'invoice_number',
    });
    expect(buildWidgetConfig('alert-list', { ...spec, titleField: ' ' })).not.toHaveProperty(
      'titleField',
    );
  });

  it('names a pivot’s measured field so it is read outside the lean columns', () => {
    const spec = { ...withEntity(DEFAULT_WIDGET_SPEC, 'Invoice'), field: 'tax' };
    expect(buildWidgetConfig('pivot-chart', spec)).toMatchObject({
      field: 'tax',
      valueField: 'tax',
    });
    expect(buildWidgetConfig('pivot-chart', { ...spec, agg: 'count' })).not.toHaveProperty(
      'valueField',
    );
    expect(buildWidgetConfig('kpi-metric', spec)).not.toHaveProperty('valueField');
    expect(specFromConfig(buildWidgetConfig('pivot-chart', spec))).toEqual(spec);
  });

  it('saves what a breakdown groups by and the one kind a widget is limited to', () => {
    const spec = {
      ...withEntity(DEFAULT_WIDGET_SPEC, 'Invoice'),
      groupBy: 'customer_name',
      onlyField: 'invoice_type',
      onlyValue: 'sales',
    };
    const saved = buildWidgetConfig('pivot-chart', spec);
    expect(saved).toMatchObject({
      group_by: 'customer_name',
      filters: { invoice_type: 'sales' },
    });
    expect(specFromConfig(saved)).toEqual(spec);
    for (const type of ['kpi-metric', 'kpi-grid', 'chart-timeseries', 'entity-list', 'alert-list'])
      expect(buildWidgetConfig(type, spec)).toMatchObject({ filters: { invoice_type: 'sales' } });
    // Half a limit is no limit.
    expect(buildWidgetConfig('kpi-metric', { ...spec, onlyValue: undefined })).not.toHaveProperty(
      'filters',
    );
    expect(
      withEntity(spec, 'Product', [{ key: 'name', label: 'Name', type: 'text' }]),
    ).toMatchObject({ groupBy: undefined, onlyField: undefined, onlyValue: undefined });
  });

  it('dates a widget by a field its entity has: sale_date only on a sale', () => {
    expect(defaultDateField('Sale')).toBe('sale_date');
    expect(defaultDateField('Invoice')).toBe('created_at');

    // Picking another entity moves a date field nobody typed.
    const invoice = withEntity(DEFAULT_WIDGET_SPEC, 'Invoice');
    expect(invoice).toMatchObject({ entity: 'Invoice', dateField: 'created_at' });
    expect(buildWidgetConfig('chart-timeseries', invoice)).toMatchObject({
      entity: 'Invoice',
      dateField: 'created_at',
    });
    expect(withEntity(invoice, 'Sale').dateField).toBe('sale_date');
    expect(withEntity({ ...invoice, dateField: ' ' }, 'Product').dateField).toBe('created_at');
    expect(buildWidgetConfig('chart-timeseries', { ...invoice, dateField: ' ' })['dateField']).toBe(
      'created_at',
    );
    // A typed one stays.
    expect(withEntity({ ...invoice, dateField: 'due_date' }, 'Sale').dateField).toBe('due_date');

    // A saved widget that names no date field opens on its entity's own.
    expect(specFromConfig({ entity: 'Invoice', period: '7d' }).dateField).toBe('created_at');
    expect(specFromConfig({ entity: 'Sale' }).dateField).toBe('sale_date');
    expect(specFromConfig({ entity: 'Invoice', date_field: 'due_date' }).dateField).toBe(
      'due_date',
    );
  });

  it('swaps fields the new records do not have for ones they do', () => {
    const moved = withEntity(DEFAULT_WIDGET_SPEC, 'Product', [
      { key: 'name', label: 'Name', type: 'text' },
      { key: 'price', label: 'Price', type: 'money' },
      {
        key: 'status',
        label: 'Status',
        type: 'enum',
        options: [{ value: 'failed', label: 'Failed' }],
      },
    ]);
    expect(moved).toMatchObject({
      entity: 'Product',
      field: 'price',
      agg: 'sum',
      columns: 'status',
      titleField: 'name',
      statusField: 'status',
      alertValues: 'failed',
      dateField: 'created_at',
    });
    expect(
      withEntity(DEFAULT_WIDGET_SPEC, 'Tag', [{ key: 'name', label: 'Name', type: 'text' }]),
    ).toMatchObject({ field: '', agg: 'count', columns: 'name' });
  });

  it('lists the newest records first and saves no chart style', () => {
    expect(buildWidgetConfig('entity-list', DEFAULT_WIDGET_SPEC)).toMatchObject({
      sort: '-created_at',
    });
    for (const type of ['chart-timeseries', 'pivot-chart', 'kpi-metric']) {
      expect(buildWidgetConfig(type, DEFAULT_WIDGET_SPEC)).not.toHaveProperty('chart_type');
    }
  });

  it('names the date and measured fields in the keys the widget query reads', () => {
    const spec = {
      ...DEFAULT_WIDGET_SPEC,
      entity: 'Invoice',
      field: 'tax',
      dateField: 'due_at',
    };
    expect(buildWidgetConfig('chart-timeseries', spec)).toMatchObject({
      dateField: 'due_at',
      valueField: 'tax',
    });
    expect(buildWidgetConfig('kpi-grid', spec)).toMatchObject({
      valueField: 'tax',
    });
    expect(buildWidgetConfig('kpi-grid', { ...spec, agg: 'count' })).not.toHaveProperty(
      'valueField',
    );
  });

  it('reopens a metric strip with the field and aggregation it was saved with', () => {
    const spec = {
      ...withEntity(DEFAULT_WIDGET_SPEC, 'Expense'),
      field: 'amount',
      agg: 'avg',
    };
    expect(specFromConfig(buildWidgetConfig('kpi-grid', spec))).toEqual(spec);
    expect(specFromConfig(buildWidgetConfig('kpi-grid', { ...spec, agg: 'count' }))).toEqual({
      ...spec,
      agg: 'count',
    });
  });

  it('keeps the count placeholder out of the measure field', () => {
    const saved = buildWidgetConfig('kpi-metric', {
      ...DEFAULT_WIDGET_SPEC,
      agg: 'count',
    });
    expect(saved).toMatchObject({ field: '__count__' });
    expect(specFromConfig(saved)).toEqual({
      ...DEFAULT_WIDGET_SPEC,
      agg: 'count',
    });
  });

  it('links the builder for a surface, an instance, or a type', () => {
    expect(widgetBuilderPath('main')).toBe('/erp/dashboard/widget-builder?dashboard=main');
    expect(widgetBuilderPath('sales', { instance: 'w 1' })).toBe(
      '/erp/dashboard/widget-builder?dashboard=sales&instance=w%201',
    );
    expect(widgetBuilderPath('pos', { type: 'kpi-grid' })).toBe(
      '/erp/dashboard/widget-builder?dashboard=pos&type=kpi-grid',
    );
  });

  it('opens the designer on a surface, leaving the main one out of the address', () => {
    expect(designerPath()).toBe('/erp/dashboard/designer');
    expect(designerPath('main')).toBe('/erp/dashboard/designer');
    expect(designerPath('sales & orders')).toBe(
      '/erp/dashboard/designer?dashboard=sales%20%26%20orders',
    );
  });
});

describe('widget builder draft', () => {
  const saved: WidgetInstanceRecord = {
    id: 'w-1',
    dashboard_key: 'sales',
    widget_type_key: 'kpi-grid',
    title: 'Takings',
    config: { entity: 'Payment', period: '7d' },
    sort_order: 0,
    default_size: 'lg',
    is_visible_default: false,
    source: 'custom',
    drill_down: { page: 'Invoices' },
  };

  it('starts a new widget blank on its surface', () => {
    expect(newWidgetDraft('pos', 'kpi-metric')).toEqual({
      dashboardKey: 'pos',
      widgetType: 'kpi-metric',
      title: '',
      spec: DEFAULT_WIDGET_SPEC,
      drillDownPage: 'Reports',
      defaultSize: 'md',
      visibleDefault: true,
    });
  });

  it('loads a saved widget, keeping the form wherever the record says nothing', () => {
    const base = newWidgetDraft('main', 'kpi-metric');
    expect(draftFromInstance(saved, base)).toEqual({
      dashboardKey: 'sales',
      widgetType: 'kpi-grid',
      title: 'Takings',
      spec: { ...withEntity(DEFAULT_WIDGET_SPEC, 'Payment'), period: '7d' },
      drillDownPage: 'Invoices',
      defaultSize: 'lg',
      visibleDefault: false,
    });
    const bare = draftFromInstance(
      {
        ...saved,
        dashboard_key: '',
        widget_type_key: '',
        default_size: undefined,
        drill_down: {},
      },
      base,
    );
    expect(bare).toMatchObject({
      dashboardKey: 'main',
      widgetType: 'kpi-metric',
      defaultSize: 'md',
      drillDownPage: 'Reports',
    });
  });

  it('tells an edited form from the one it started as', () => {
    const base = newWidgetDraft('main', 'kpi-metric');
    expect(sameDraft(base, { ...base, spec: { ...base.spec } })).toBe(true);
    expect(sameDraft(base, { ...base, title: 'Takings' })).toBe(false);
    expect(sameDraft(base, { ...base, visibleDefault: false })).toBe(false);
    expect(sameDraft(base, { ...base, spec: { ...base.spec, field: 'amount' } })).toBe(false);
  });
});

import { useId } from 'react';
import { Chip, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { WIDGET_ENTITY_OPTIONS, WIDGET_PERIOD_OPTIONS } from '../lib/dashboardDesigner';
import { defaultDateField, type WidgetSpec } from '../lib/widgetSpec';
import { SelectField, type SelectChoice } from './SelectField';

const ENTITY_CHOICES: readonly SelectChoice[] = WIDGET_ENTITY_OPTIONS;

const AGG_CHOICES: readonly SelectChoice[] = [
  { value: 'sum', label: 'Sum' },
  { value: 'count', label: 'Count' },
  { value: 'avg', label: 'Average' },
];

/** Field names and codes: no autofill, no spelling marks. */
const CODE_INPUT = { autoComplete: 'off', spellCheck: false } as const;

/**
 * The widget builder's data source: which records a query-backed widget
 * reads, how it adds them up, and the fields its type needs on top.
 */
export function WidgetSourceFields({
  widgetType,
  spec,
  onChange,
}: {
  readonly widgetType: string;
  readonly spec: WidgetSpec;
  readonly onChange: <K extends keyof WidgetSpec>(key: K, value: WidgetSpec[K]) => void;
}) {
  const headingId = useId();
  return (
    <ErpStack
      tight
      role="group"
      aria-labelledby={headingId}
      className="rounded-[var(--radius)] border border-edge bg-panel2/30 p-[var(--erp-panel-pad,0.75rem)]"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span
          id={headingId}
          className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}
        >
          Data source configuration
        </span>
        <Chip tone="accent" icon={null}>
          {widgetType}
        </Chip>
      </div>

      <ErpGrid min="10rem" fit>
        <SelectField
          label="Entity"
          value={spec.entity}
          onChange={(value) => onChange('entity', value)}
          options={ENTITY_CHOICES}
        />
        <SelectField
          label="Aggregation"
          value={spec.agg}
          onChange={(value) => onChange('agg', value)}
          options={AGG_CHOICES}
        />
        <SelectField
          label="Timeframe"
          value={spec.period}
          onChange={(value) => onChange('period', value)}
          options={WIDGET_PERIOD_OPTIONS}
        />
      </ErpGrid>

      <ErpGrid min="13rem" fit>
        <Field label="Measure field" hint="The record field to add up or average, such as total.">
          <TextInput
            {...CODE_INPUT}
            value={spec.field}
            onChange={(e) => onChange('field', e.target.value)}
            placeholder="total"
          />
        </Field>
        {widgetType === 'chart-timeseries' && (
          <Field label="Date field" hint="The record field that places each point on its day.">
            <TextInput
              {...CODE_INPUT}
              value={spec.dateField}
              onChange={(e) => onChange('dateField', e.target.value)}
              placeholder={defaultDateField(spec.entity)}
            />
          </Field>
        )}
      </ErpGrid>

      {widgetType === 'entity-list' && (
        <Field
          label="Columns (comma separated)"
          hint="Up to five record fields to show on each row, in order."
        >
          <TextInput
            {...CODE_INPUT}
            value={spec.columns}
            onChange={(e) => onChange('columns', e.target.value)}
            placeholder="invoice_number,total,status"
          />
        </Field>
      )}

      {widgetType === 'alert-list' && (
        <ErpGrid min="13rem" fit>
          <Field label="Title field" hint="The record field each alert is named by.">
            <TextInput
              {...CODE_INPUT}
              value={spec.titleField}
              onChange={(e) => onChange('titleField', e.target.value)}
              placeholder="invoice_number"
            />
          </Field>
          <Field label="Status field" hint="The record field the alert values are matched against.">
            <TextInput
              {...CODE_INPUT}
              value={spec.statusField}
              onChange={(e) => onChange('statusField', e.target.value)}
            />
          </Field>
          <Field
            label="Alert values (comma separated)"
            hint="Records whose status is one of these are listed."
          >
            <TextInput
              {...CODE_INPUT}
              value={spec.alertValues}
              onChange={(e) => onChange('alertValues', e.target.value)}
            />
          </Field>
        </ErpGrid>
      )}
    </ErpStack>
  );
}

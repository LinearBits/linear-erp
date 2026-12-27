import { useId } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { humanize, type ErpEntityField } from '@erp/kit/entity';
import { ChoiceChecklist } from '@erp/components/ChoiceChecklist';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { useEntityFields } from '@erp/components/registryContext';
import { WIDGET_ENTITY_OPTIONS, WIDGET_PERIOD_OPTIONS } from '../lib/dashboardDesigner';
import { defaultDateField, isMeasure, splitList, type WidgetSpec } from '../lib/widgetSpec';
import { SelectField, type SelectChoice } from './SelectField';

const AGG_CHOICES: readonly SelectChoice[] = [
  { value: 'sum', label: 'Total' },
  { value: 'count', label: 'Number of records' },
  { value: 'avg', label: 'Average' },
];

const MAX_COLUMNS = 5;

/** `choices`, and what a saved widget holds even when it is not among them. */
function withHeld(
  choices: readonly SelectChoice[],
  held: readonly string[],
): readonly SelectChoice[] {
  const extra = held.filter((value) => value && !choices.some((c) => c.value === value));
  return [...choices, ...extra.map((value) => ({ value, label: humanize(value) }))];
}

const choicesOf = (fields: readonly ErpEntityField[]): readonly SelectChoice[] =>
  fields.map((field) => ({ value: field.key, label: field.label }));

/**
 * The widget builder's data source: which records a query-backed widget
 * reads, how it adds them up, and the fields its type needs on top.
 */
export function WidgetSourceFields({
  widgetType,
  spec,
  limitError,
  onChange,
}: {
  readonly widgetType: string;
  readonly spec: WidgetSpec;
  /** Why the limit cannot be used as it stands. */
  readonly limitError?: string | undefined;
  readonly onChange: <K extends keyof WidgetSpec>(key: K, value: WidgetSpec[K]) => void;
}) {
  const headingId = useId();
  const fields = useEntityFields(spec.entity);
  const dateField = spec.dateField || defaultDateField(spec.entity);
  const dates = choicesOf(fields.filter((f) => f.type === 'date' || f.type === 'datetime'));
  const statuses = fields.find((f) => f.key === spec.statusField)?.options ?? [];
  const columns = splitList(spec.columns);
  const alertValues = splitList(spec.alertValues);
  const groups = choicesOf(fields.filter((f) => f.type === 'enum' || f.type === 'text'));
  const onlyField = spec.onlyField ?? '';
  const onlyValue = spec.onlyValue ?? '';
  const onlyOptions = fields.find((f) => f.key === onlyField)?.options ?? [];
  const select = (
    label: string,
    key: 'field' | 'titleField' | 'statusField',
    choices: readonly SelectChoice[],
  ) => (
    <SelectField
      label={label}
      value={spec[key]}
      onChange={(value) => onChange(key, value)}
      options={[
        ...(spec[key] ? [] : [{ value: '', label: 'Choose one' }]),
        ...withHeld(choices, [spec[key]]),
      ]}
    />
  );
  return (
    <ErpStack
      tight
      role="group"
      aria-labelledby={headingId}
      className="rounded-[var(--radius)] border border-edge bg-panel2/30 p-[var(--erp-panel-pad,0.75rem)]"
    >
      <span id={headingId} className={cn(chromeText.sm, 'font-medium text-ink')}>
        What to show
      </span>

      <ErpGrid min="10rem" fit>
        <SelectField
          label="Records"
          value={spec.entity}
          onChange={(value) => onChange('entity', value)}
          options={withHeld(WIDGET_ENTITY_OPTIONS, [spec.entity])}
        />
        <SelectField
          label="Calculation"
          value={spec.agg}
          onChange={(value) => onChange('agg', value)}
          options={AGG_CHOICES}
        />
        <SelectField
          label="Period"
          value={spec.period}
          onChange={(value) => onChange('period', value)}
          options={WIDGET_PERIOD_OPTIONS}
        />
      </ErpGrid>

      {(spec.agg !== 'count' || widgetType === 'chart-timeseries') && (
        <ErpGrid min="13rem" fit>
          {spec.agg !== 'count' &&
            select('Figure to add up or average', 'field', choicesOf(fields.filter(isMeasure)))}
          {widgetType === 'chart-timeseries' && (
            <SelectField
              label="Date of each point"
              value={dateField}
              onChange={(value) => onChange('dateField', value)}
              options={withHeld(
                dates.some((d) => d.value === 'created_at')
                  ? dates
                  : [...dates, { value: 'created_at', label: 'Created' }],
                [dateField],
              )}
            />
          )}
        </ErpGrid>
      )}

      {widgetType === 'pivot-chart' && (
        <SelectField
          label="Break down by"
          value={spec.groupBy ?? ''}
          onChange={(value) => onChange('groupBy', value || undefined)}
          options={[
            { value: '', label: 'Status' },
            ...withHeld(
              groups.filter((group) => group.value !== 'status'),
              [spec.groupBy ?? ''],
            ),
          ]}
        />
      )}

      <ErpGrid min="13rem" fit>
        <SelectField
          label="Limit to one kind, by"
          value={onlyField}
          onChange={(value) => {
            onChange('onlyField', value || undefined);
            onChange('onlyValue', undefined);
          }}
          options={[
            { value: '', label: 'Nothing, read every record' },
            ...withHeld(choicesOf(fields.filter((f) => f.type === 'enum')), [onlyField]),
          ]}
        />
        {onlyField && onlyOptions.length > 0 && (
          <SelectField
            label="Which one"
            value={onlyValue}
            error={limitError}
            onChange={(value) => onChange('onlyValue', value || undefined)}
            options={[{ value: '', label: 'Choose one' }, ...withHeld(onlyOptions, [onlyValue])]}
          />
        )}
        {onlyField && onlyOptions.length === 0 && (
          <Field
            label="Which one"
            hint="As it is stored, such as sales or purchase."
            {...(limitError ? { error: limitError } : {})}
          >
            <TextInput
              value={onlyValue}
              autoComplete="off"
              placeholder="sales"
              onChange={(e) => onChange('onlyValue', e.target.value || undefined)}
            />
          </Field>
        )}
      </ErpGrid>

      {widgetType === 'entity-list' && (
        <ChoiceChecklist
          legend="Columns"
          hint={`Up to ${MAX_COLUMNS}, shown in the order you tick them.`}
          max={MAX_COLUMNS}
          choices={withHeld(choicesOf(fields.filter((f) => f.type !== 'json')), columns)}
          value={columns}
          onChange={(value) => onChange('columns', value.join(','))}
        />
      )}

      {widgetType === 'alert-list' && (
        <>
          <ErpGrid min="13rem" fit>
            {select(
              'Name of each row',
              'titleField',
              choicesOf(fields.filter((f) => f.type === 'text')),
            )}
            {select(
              'Status to check',
              'statusField',
              choicesOf(fields.filter((f) => f.type === 'enum' || f.key.endsWith('status'))),
            )}
          </ErpGrid>
          {statuses.length > 0 ? (
            <ChoiceChecklist
              legend="List records that are"
              choices={withHeld(statuses, alertValues)}
              value={alertValues}
              onChange={(value) => onChange('alertValues', value.join(','))}
            />
          ) : (
            <Field
              label="List records whose status is"
              hint="Separate more than one with a comma, such as overdue, failed."
            >
              <TextInput
                value={spec.alertValues}
                autoComplete="off"
                onChange={(e) => onChange('alertValues', e.target.value)}
              />
            </Field>
          )}
        </>
      )}
    </ErpStack>
  );
}

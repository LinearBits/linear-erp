import { useId } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextArea, TextInput } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { RefPicker } from '@erp/components/RefPicker';
import {
  defaultOperatorValue,
  filterOperatorsForField,
  type ExportFilterOperator,
  type ExportFilterRule,
} from '../lib/exportRequest';

interface ExportFilterBuilderProps {
  readonly fields: readonly ErpEntityField[];
  readonly rules: readonly ExportFilterRule[];
  readonly rawJson: string;
  readonly useRawJson: boolean;
  readonly resetOnSwitch: boolean;
  readonly error: string | null;
  readonly onRulesChange: (next: readonly ExportFilterRule[]) => void;
  readonly onRawJsonChange: (next: string) => void;
  readonly onToggleRawJson: (raw: boolean) => void;
}

export function ExportFilterBuilder({
  fields,
  rules,
  rawJson,
  useRawJson,
  resetOnSwitch,
  error,
  onRulesChange,
  onRawJsonChange,
  onToggleRawJson,
}: ExportFilterBuilderProps) {
  const baseId = useId();
  const fieldByKey = new Map(fields.map((f) => [f.key, f]));

  const addRule = () => {
    const first = fields[0];
    const operators = filterOperatorsForField(first);
    const next: ExportFilterRule = {
      id: `${baseId}-${Date.now()}-${rules.length}`,
      field: first?.key ?? '',
      operator: operators[0]?.value ?? 'eq',
      value: defaultOperatorValue(first),
    };
    onRulesChange([...rules, next]);
  };

  const updateRule = (id: string, patch: Partial<ExportFilterRule>) => {
    onRulesChange(rules.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  };

  const removeRule = (id: string) => {
    onRulesChange(rules.filter((r) => r.id !== id));
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col">
          <span className={cn(chromeText.sm, 'font-medium text-ink')}>Filter rows</span>
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Only export rows matching all of these conditions.
          </span>
        </div>
        <button
          tabIndex={0}
          type="button"
          className={cn(
            chromeText.xs,
            'rounded text-accent underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/70',
          )}
          onClick={() => onToggleRawJson(!useRawJson)}
        >
          {resetOnSwitch
            ? 'Clear JSON and use filter builder'
            : useRawJson
              ? 'Use filter builder'
              : 'Write filter as JSON'}
        </button>
      </div>

      {useRawJson ? (
        <Field label="Filter JSON" dense error={error}>
          <TextArea
            rows={3}
            value={rawJson}
            spellCheck={false}
            onChange={(e) => onRawJsonChange(e.target.value)}
            placeholder='{"status": "active"}'
            className={cn('font-mono text-xs', error && 'border-bad')}
          />
        </Field>
      ) : (
        <div className="flex flex-col gap-2">
          {rules.map((rule, index) => {
            const field = fieldByKey.get(rule.field);
            const operators = filterOperatorsForField(field);
            const rowNum = index + 1;
            const invalidRow = Boolean(error && (!rule.field.trim() || !rule.value.trim()));
            return (
              <div
                key={rule.id}
                className="grid items-end gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 p-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,10rem)_minmax(0,1fr)_auto]"
              >
                <Field label={rowNum === 1 ? 'Field' : `Field ${rowNum}`} dense>
                  {fields.length > 0 ? (
                    <select
                      aria-label={`Filter field ${rowNum}`}
                      className={cn(INPUT_CLS, 'erp-select')}
                      value={rule.field}
                      onChange={(e) => {
                        const nextField = fieldByKey.get(e.target.value);
                        const nextOps = filterOperatorsForField(nextField);
                        const opValid = nextOps.some((o) => o.value === rule.operator);
                        updateRule(rule.id, {
                          field: e.target.value,
                          operator: opValid ? rule.operator : (nextOps[0]?.value ?? 'eq'),
                          value: defaultOperatorValue(nextField),
                        });
                      }}
                    >
                      <option value="">Choose field…</option>
                      {fields.map((f) => (
                        <option key={f.key} value={f.key}>
                          {f.label}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <TextInput
                      aria-label={`Filter field ${rowNum}`}
                      value={rule.field}
                      placeholder="status"
                      spellCheck={false}
                      onChange={(e) => updateRule(rule.id, { field: e.target.value })}
                    />
                  )}
                </Field>

                <Field label={rowNum === 1 ? 'Condition' : `Condition ${rowNum}`} dense>
                  <select
                    aria-label={`Filter condition ${rowNum}`}
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={rule.operator}
                    onChange={(e) =>
                      updateRule(rule.id, { operator: e.target.value as ExportFilterOperator })
                    }
                  >
                    {operators.map((op) => (
                      <option key={op.value} value={op.value}>
                        {op.label}
                      </option>
                    ))}
                  </select>
                </Field>

                <Field label={rowNum === 1 ? 'Value' : `Value ${rowNum}`} dense>
                  <RuleValueInput
                    field={field}
                    value={rule.value}
                    rowNum={rowNum}
                    invalid={invalidRow}
                    onChange={(value) => updateRule(rule.id, { value })}
                  />
                </Field>

                <Btn
                  type="button"
                  size="sm"
                  variant="quiet"
                  aria-label={`Remove filter ${rowNum}`}
                  icon={<XIcon className="size-3.5" />}
                  onClick={() => removeRule(rule.id)}
                />
              </div>
            );
          })}
          {error && (
            <p role="alert" className={cn(chromeText.xs, 'm-0 text-bad')}>
              {error}
            </p>
          )}
          <div>
            <Btn
              type="button"
              size="xs"
              variant="quiet"
              icon={<PlusIcon className="size-3.5" />}
              onClick={addRule}
            >
              Add filter
            </Btn>
          </div>
        </div>
      )}
    </div>
  );
}

function RuleValueInput({
  field,
  value,
  rowNum,
  invalid,
  onChange,
}: {
  readonly field: ErpEntityField | undefined;
  readonly value: string;
  readonly rowNum: number;
  readonly invalid: boolean;
  readonly onChange: (value: string) => void;
}) {
  if (field?.type === 'ref' && field.refEntity) {
    return (
      <RefPicker
        entity={field.refEntity}
        filter={field.refFilter}
        name={`export-filter-${rowNum}`}
        label={`Filter value ${rowNum}`}
        aria-invalid={invalid || undefined}
        value={value}
        placeholder={`Find ${field.label.toLowerCase()}`}
        onChange={onChange}
      />
    );
  }
  if (field?.options?.length) {
    return (
      <select
        aria-label={`Filter value ${rowNum}`}
        aria-invalid={invalid || undefined}
        className={cn(INPUT_CLS, 'erp-select', invalid && 'border-bad')}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">Choose value…</option>
        {field.options.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
    );
  }
  if (field?.type === 'boolean') {
    return (
      <select
        aria-label={`Filter value ${rowNum}`}
        aria-invalid={invalid || undefined}
        className={cn(INPUT_CLS, 'erp-select', invalid && 'border-bad')}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">Choose…</option>
        <option value="true">Yes</option>
        <option value="false">No</option>
      </select>
    );
  }
  const inputType =
    field?.type === 'date' || field?.type === 'datetime'
      ? 'date'
      : field?.type === 'number' || field?.type === 'money' || field?.type === 'integer'
        ? 'number'
        : 'text';
  return (
    <TextInput
      aria-label={`Filter value ${rowNum}`}
      aria-invalid={invalid || undefined}
      type={inputType}
      step={inputType === 'number' ? 'any' : undefined}
      value={value}
      placeholder="Value"
      className={cn(invalid && 'border-bad')}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

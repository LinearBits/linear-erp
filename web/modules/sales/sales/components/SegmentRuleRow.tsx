import { useId } from 'react';
import { CopyIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { isList, newRule, ruleFields, ruleOps, type RuleDraft } from '../lib/segmentRules';
import { ChoiceChips, type ChipChoice } from './ChoiceChips';

export interface SegmentChoices {
  readonly groups: readonly ChipChoice[];
  readonly cities: readonly ChipChoice[];
  readonly tags: readonly ChipChoice[];
}

function Select({
  id,
  name,
  label,
  value,
  options,
  disabled,
  onChange,
}: {
  readonly id: string;
  readonly name: string;
  readonly label: string;
  readonly value: string;
  readonly options: readonly ChipChoice[];
  readonly disabled: boolean;
  readonly onChange: (value: string) => void;
}) {
  const known = options.some((o) => o.value === value);
  return (
    <select
      id={id}
      name={name}
      aria-label={label}
      className={cn(INPUT_CLS, 'erp-select')}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    >
      {!known && (
        <option value={value}>{value ? 'A field no longer in use' : 'Choose a value'}</option>
      )}
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

const MONTH_CHOICES: readonly ChipChoice[] = [
  { value: '1', label: 'January' },
  { value: '2', label: 'February' },
  { value: '3', label: 'March' },
  { value: '4', label: 'April' },
  { value: '5', label: 'May' },
  { value: '6', label: 'June' },
  { value: '7', label: 'July' },
  { value: '8', label: 'August' },
  { value: '9', label: 'September' },
  { value: '10', label: 'October' },
  { value: '11', label: 'November' },
  { value: '12', label: 'December' },
];

/** One rule of a segment: what it is about, what is asked, and the answer. */
export function SegmentRuleRow({
  n,
  rule,
  own,
  choices,
  currency,
  error,
  disabled,
  onChange,
  onRemove,
  onDuplicate,
}: {
  readonly n: number;
  readonly rule: RuleDraft;
  readonly own: readonly ErpEntityField[];
  readonly choices: SegmentChoices;
  readonly currency: string;
  readonly error: string | null;
  readonly disabled: boolean;
  readonly onChange: (rule: RuleDraft) => void;
  readonly onRemove: () => void;
  readonly onDuplicate: (() => void) | undefined;
}) {
  const errorId = useId();
  const mine = own.find((f) => f.key === rule.field);
  const set = (patch: Partial<RuleDraft>) => onChange({ ...rule, ...patch });
  const amount = rule.field === 'spent' || rule.field === 'orders';
  const birthdayMonths = rule.field === 'birthday' && rule.op === 'in_month';
  const span =
    amount ||
    (rule.field === 'last_purchase' && rule.op !== 'never') ||
    (rule.field === 'birthday' && rule.op === 'within');
  const typed = mine && rule.op !== 'filled' && rule.op !== 'empty';
  const invalid = error ? { 'aria-invalid': true, 'aria-describedby': errorId } : {};
  return (
    <li className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge p-2.5">
      <fieldset className="m-0 grid min-w-0 grid-cols-1 items-start gap-1.5 border-0 p-0 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.6fr)_auto]">
        <legend className="sr-only">{`Rule ${n}`}</legend>
        <Select
          id={`segment-rule-${n}-about`}
          name={`rule-${n}-about`}
          label={`Rule ${n}: about`}
          value={rule.field}
          options={ruleFields(own)}
          disabled={disabled}
          onChange={(field) => onChange({ ...newRule(field, own), key: rule.key })}
        />
        <Select
          id={`segment-rule-${n}-asks`}
          name={`rule-${n}-asks`}
          label={`Rule ${n}: asks`}
          value={rule.op}
          options={ruleOps(rule.field, own)}
          disabled={disabled}
          onChange={(op) => set({ op })}
        />
        <div className="flex min-w-0 flex-col gap-1.5">
          {amount && (
            <TextInput
              {...invalid}
              aria-label={`Rule ${n}: ${rule.field === 'spent' ? `amount in ${currency}` : 'purchases'}`}
              inputMode={rule.field === 'spent' ? 'decimal' : 'numeric'}
              autoComplete="off"
              value={rule.value}
              disabled={disabled}
              placeholder={rule.field === 'spent' ? currency : 'How many'}
              onChange={(e) => set({ value: e.target.value })}
            />
          )}
          {span && (
            <span className={cn(chromeText.sm, 'flex items-center gap-1.5 text-ink2')}>
              {amount && <span className="shrink-0">in the last</span>}
              <TextInput
                {...(amount ? {} : invalid)}
                aria-label={`Rule ${n}: days`}
                className="w-20"
                inputMode="numeric"
                autoComplete="off"
                value={rule.days}
                disabled={disabled}
                placeholder={amount ? 'ever' : ''}
                onChange={(e) => set({ days: e.target.value })}
              />
              <span>days</span>
            </span>
          )}
          {(isList(rule.field) || birthdayMonths) && (
            <ChoiceChips
              label={`rule ${n}`}
              value={rule.values}
              strict={rule.field === 'group' || birthdayMonths}
              choices={
                birthdayMonths
                  ? MONTH_CHOICES
                  : rule.field === 'group'
                    ? choices.groups
                    : rule.field === 'city'
                      ? choices.cities
                      : choices.tags
              }
              disabled={disabled}
              onChange={(values) => set({ values })}
            />
          )}
          {typed &&
            (mine.options ? (
              <Select
                id={`segment-rule-${n}-value`}
                name={`rule-${n}-value`}
                label={`Rule ${n}: value`}
                value={rule.value}
                options={mine.options}
                disabled={disabled}
                onChange={(value) => set({ value })}
              />
            ) : (
              <TextInput
                {...invalid}
                aria-label={`Rule ${n}: value`}
                type={mine.type === 'date' ? 'date' : 'text'}
                {...(mine.type === 'number' ? { inputMode: 'decimal' as const } : {})}
                autoComplete="off"
                value={rule.value}
                disabled={disabled}
                onChange={(e) => set({ value: e.target.value })}
              />
            ))}
        </div>
        {!disabled && (
          <div className="flex gap-1">
            <Btn
              type="button"
              variant="quiet"
              aria-label={`Duplicate rule ${n}`}
              disabled={!onDuplicate}
              icon={<CopyIcon className="size-3.5" />}
              onClick={onDuplicate}
            />
            <Btn
              type="button"
              variant="quiet"
              aria-label={`Remove rule ${n}`}
              icon={<Trash2Icon className="size-3.5" />}
              onClick={onRemove}
            />
          </div>
        )}
      </fieldset>
      {error && (
        <p id={errorId} role="alert" className={cn(chromeText.xs, 'm-0 font-medium text-bad')}>
          {error}
        </p>
      )}
    </li>
  );
}

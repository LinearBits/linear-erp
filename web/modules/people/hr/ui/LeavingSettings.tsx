import type { ReactNode } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid, ErpSection, ErpSwitch } from '@erp/components/PageKit';

interface ServiceStep {
  readonly from_years: number;
  readonly amount: number;
  readonly unit: 'days' | 'months';
}

interface ResignedStep {
  readonly from_years: number;
  readonly percent: number;
}

export interface LeavingValues {
  readonly leaving_month_days?: number;
  readonly leaving_leave_taxable?: boolean;
  readonly end_of_service_tiers?: readonly ServiceStep[];
  readonly end_of_service_resigned_tiers?: readonly ResignedStep[];
  readonly end_of_service_min_years?: number;
  readonly end_of_service_max_months?: number;
  readonly end_of_service_whole_years?: boolean;
  readonly end_of_service_taxable?: boolean;
}

const NUMBER = 'w-24';

function StepNumber({
  label,
  value,
  max,
  onChange,
}: {
  readonly label: string;
  readonly value: number;
  readonly max?: number;
  readonly onChange: (value: number) => void;
}) {
  return (
    <TextInput
      type="number"
      inputMode="decimal"
      min={0}
      max={max}
      step="any"
      aria-label={label}
      className={NUMBER}
      value={String(value)}
      onChange={(e) => onChange(Number(e.target.value))}
    />
  );
}

/** A list of steps by years of service, each starting where the last one ends. */
function Steps<T extends { readonly from_years: number }>({
  legend,
  hint,
  none,
  addLabel,
  rows,
  fresh,
  disabled,
  onChange,
  children,
}: {
  readonly legend: string;
  readonly hint: string;
  /** What no steps at all means. */
  readonly none: string;
  readonly addLabel: string;
  readonly rows: readonly T[];
  readonly fresh: (fromYears: number) => T;
  readonly disabled: boolean;
  readonly onChange: (rows: readonly T[]) => void;
  /** The cells after "from year". */
  readonly children: (row: T, name: string, set: (patch: Partial<T>) => void) => ReactNode;
}) {
  return (
    <fieldset disabled={disabled} className="flex flex-col gap-2 border-0 p-0">
      <legend className={cn(chromeText.sm, 'font-medium text-ink')}>{legend}</legend>
      <p className={cn(chromeText.xs, 'text-ink3')}>{hint}</p>
      {rows.length === 0 && <p className={cn(chromeText.sm, 'text-ink2')}>{none}</p>}
      {rows.map((row, index) => {
        const set = (patch: Partial<T>) =>
          onChange(rows.map((r, i) => (i === index ? { ...r, ...patch } : r)));
        const name = `step ${index + 1}`;
        return (
          <div
            key={index}
            className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}
          >
            From year
            <StepNumber
              label={`Years of service, ${name}`}
              value={row.from_years}
              onChange={(from_years) => set({ from_years } as Partial<T>)}
            />
            {children(row, name, set)}
            {!disabled && (
              <Btn
                type="button"
                size="sm"
                variant="ghost"
                aria-label={`Remove ${name}: ${legend}`}
                icon={<Trash2Icon className="size-3.5" />}
                onClick={() => onChange(rows.filter((_, i) => i !== index))}
              />
            )}
          </div>
        );
      })}
      {!disabled && (
        <div>
          <Btn
            type="button"
            size="sm"
            variant="quiet"
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => {
              const last = rows.at(-1);
              onChange([...rows, fresh(last ? last.from_years + 1 : 0)]);
            }}
          >
            {addLabel}
          </Btn>
        </div>
      )}
    </fieldset>
  );
}

/**
 * What a leaver is paid besides the last salary. It ships with no figures: the
 * law and the contract say what applies, and the company fills them in.
 */
export function LeavingSettings({
  value,
  disabled,
  onChange,
}: {
  readonly value: LeavingValues;
  readonly disabled: boolean;
  readonly onChange: <K extends keyof LeavingValues>(key: K, value: LeavingValues[K]) => void;
}) {
  const tiers = value.end_of_service_tiers ?? [];
  const resigned = value.end_of_service_resigned_tiers ?? [];
  return (
    <ErpSection
      title="When somebody leaves"
      description="What the final settlement works out. Nothing is set for you: enter what your law and contracts say. Which leave is paid out is set on each leave type."
      padded
      stack
    >
      <ErpGrid min="12rem">
        <Field
          label="Days in a month of pay"
          hint="A day of pay is a month of pay divided by this. 0: not set, so nothing counted in days can be paid out."
        >
          <TextInput
            type="number"
            min="0"
            max="31"
            step="any"
            disabled={disabled}
            value={String(value.leaving_month_days ?? 0)}
            onChange={(e) => onChange('leaving_month_days', Number(e.target.value))}
          />
        </Field>
        <Field label="Years needed for end of service" hint="0: from the first day.">
          <TextInput
            type="number"
            min="0"
            step="any"
            disabled={disabled}
            value={String(value.end_of_service_min_years ?? 0)}
            onChange={(e) => onChange('end_of_service_min_years', Number(e.target.value))}
          />
        </Field>
        <Field label="At most this many months of pay" hint="0: no limit.">
          <TextInput
            type="number"
            min="0"
            step="any"
            disabled={disabled}
            value={String(value.end_of_service_max_months ?? 0)}
            onChange={(e) => onChange('end_of_service_max_months', Number(e.target.value))}
          />
        </Field>
      </ErpGrid>
      <Steps
        legend="End of service"
        hint="Pay for each year of service. Each step counts for the years from its start to the next step."
        none="No steps: no end-of-service pay is worked out."
        addLabel="Add a step"
        rows={tiers}
        fresh={(from_years): ServiceStep => ({ from_years, amount: 0, unit: 'days' })}
        disabled={disabled}
        onChange={(rows) => onChange('end_of_service_tiers', rows)}
      >
        {(row, name, set) => (
          <>
            pay
            <StepNumber
              label={`Pay for each year, ${name}`}
              value={row.amount}
              onChange={(amount) => set({ amount })}
            />
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              aria-label={`Paid in, ${name}`}
              value={row.unit}
              onChange={(e) => set({ unit: e.target.value === 'months' ? 'months' : 'days' })}
            >
              <option value="days">days of pay a year</option>
              <option value="months">months of pay a year</option>
            </select>
          </>
        )}
      </Steps>
      <Steps
        legend="Part kept after resigning"
        hint="The share of end of service somebody who resigns gets, by years of service. The first step starts at 0 years."
        none="No steps: somebody who resigns gets all of it."
        addLabel="Add a share"
        rows={resigned}
        fresh={(from_years) => ({ from_years, percent: 100 })}
        disabled={disabled}
        onChange={(rows) => onChange('end_of_service_resigned_tiers', rows)}
      >
        {(row, name, set) => (
          <>
            gets
            <StepNumber
              label={`Percent of it, ${name}`}
              value={row.percent}
              max={100}
              onChange={(percent) => set({ percent })}
            />
            % of it
          </>
        )}
      </Steps>
      <ErpSwitch
        label="Count whole years of service only"
        hint="Off: a part of a year counts by its days."
        checked={value.end_of_service_whole_years ?? false}
        disabled={disabled}
        onChange={(next) => onChange('end_of_service_whole_years', next)}
      />
      <ErpSwitch
        label="End of service is taxed"
        checked={value.end_of_service_taxable ?? true}
        disabled={disabled}
        onChange={(next) => onChange('end_of_service_taxable', next)}
      />
      <ErpSwitch
        label="Unused leave paid out is taxed"
        checked={value.leaving_leave_taxable ?? true}
        disabled={disabled}
        onChange={(next) => onChange('leaving_leave_taxable', next)}
      />
    </ErpSection>
  );
}

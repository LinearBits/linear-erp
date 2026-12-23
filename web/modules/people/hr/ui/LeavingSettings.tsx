import { cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid, ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { StepNumber, StepRows } from './StepRows';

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

const SERVICE_YEARS = { key: 'from_years', lead: 'From year', label: 'Years of service' } as const;

const nextYear = (last: { readonly from_years: number } | undefined) =>
  last ? last.from_years + 1 : 0;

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
      <StepRows
        from={SERVICE_YEARS}
        legend="End of service"
        hint="Pay for each year of service. Each step counts for the years from its start to the next step."
        none="No steps: no end-of-service pay is worked out."
        addLabel="Add a step"
        rows={tiers}
        fresh={(last): ServiceStep => ({ from_years: nextYear(last), amount: 0, unit: 'days' })}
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
      </StepRows>
      <StepRows
        from={SERVICE_YEARS}
        legend="Part kept after resigning"
        hint="The share of end of service somebody who resigns gets, by years of service. The first step starts at 0 years."
        none="No steps: somebody who resigns gets all of it."
        addLabel="Add a share"
        rows={resigned}
        fresh={(last) => ({ from_years: nextYear(last), percent: 100 })}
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
      </StepRows>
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

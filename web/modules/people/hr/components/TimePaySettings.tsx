import { Field, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid, ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { NumberBox } from '@erp/components/NumberBox';
import { StepNumber, StepRows } from './StepRows';

interface LateStep {
  readonly from_minutes: number;
  readonly day_percent: number;
}

export interface TimePayValues {
  readonly overtime_enabled?: boolean;
  readonly overtime_after_hours?: number;
  readonly overtime_multiplier?: number;
  readonly overtime_weekly_after_hours?: number;
  readonly overtime_rest_day_multiplier?: number;
  readonly overtime_holiday_multiplier?: number;
  readonly overtime_timesheet_rule?: boolean;
  readonly overtime_salaried_from?: string;
  readonly overtime_month_hours?: number;
  readonly absence_deduction_from?: string;
  readonly late_deduction_from?: string;
  readonly late_deduction_steps?: readonly LateStep[];
}

type NumberKey = {
  [K in keyof TimePayValues]-?: number extends TimePayValues[K] ? K : never;
}[keyof TimePayValues];

const MINUTES_LATE = {
  key: 'from_minutes',
  lead: 'From',
  label: 'Minutes late',
} as const;

const OVERTIME_NUMBERS: readonly {
  readonly key: NumberKey;
  readonly label: string;
  readonly hint: string;
  readonly fallback: number;
  readonly max: number;
}[] = [
  {
    key: 'overtime_after_hours',
    label: 'Hours a day before overtime',
    hint: 'Approved hours of a day over this are overtime.',
    fallback: 8,
    max: 24,
  },
  {
    key: 'overtime_weekly_after_hours',
    label: 'Hours a week before overtime',
    hint: '0: no weekly limit. An hour over both limits counts once.',
    fallback: 0,
    max: 168,
  },
  {
    key: 'overtime_multiplier',
    label: 'Overtime rate (times)',
    hint: 'Times the pay of a normal hour.',
    fallback: 1.5,
    max: 5,
  },
  {
    key: 'overtime_rest_day_multiplier',
    label: 'Rate on weekly days off (times)',
    hint: '0: like any other day. Else every hour worked that day.',
    fallback: 0,
    max: 5,
  },
  {
    key: 'overtime_holiday_multiplier',
    label: 'Rate on public holidays (times)',
    hint: '0: like any other day. Else every hour worked that day.',
    fallback: 0,
    max: 5,
  },
];

/**
 * How extra hours, absence and lateness change pay. All of it is off until the
 * company turns it on, each from a day, so nothing already paid changes.
 */
export function TimePaySettings({
  value,
  disabled,
  onChange,
}: {
  readonly value: TimePayValues;
  readonly disabled: boolean;
  readonly onChange: <K extends keyof TimePayValues>(key: K, value: TimePayValues[K]) => void;
}) {
  const overtime = value.overtime_enabled ?? false;
  const number = (key: NumberKey, fallback: number, max: number) => (
    <NumberBox
      max={max}
      disabled={disabled}
      value={value[key] ?? fallback}
      onValue={(next) => onChange(key, next)}
    />
  );
  return (
    <ErpSection
      title="Overtime, absence and lateness"
      description="Off until you turn it on. Enter the rates your law and contracts set."
      padded
      stack
    >
      <ErpSwitch
        label="Pay overtime"
        hint="Extra approved timesheet hours are paid at the rates below. Someone whose pay already covers them is marked on their employee record."
        checked={overtime}
        disabled={disabled}
        onChange={(next) => onChange('overtime_enabled', next)}
      />
      {overtime && (
        <>
          <ErpGrid min="12rem">
            {OVERTIME_NUMBERS.map((f) => (
              <Field key={f.key} label={f.label} hint={f.hint}>
                {number(f.key, f.fallback, f.max)}
              </Field>
            ))}
            <Field
              label="Salaried staff get overtime from"
              hint="Blank: their salary covers it. Else it is paid on top, for approved hours from this day on."
            >
              <TextInput
                type="date"
                disabled={disabled}
                value={value.overtime_salaried_from ?? ''}
                onChange={(e) => onChange('overtime_salaried_from', e.target.value)}
              />
            </Field>
            {value.overtime_salaried_from && (
              <Field
                label="Hours in a month of salary"
                required
                hint="An hour of overtime is a month of salary divided by this."
              >
                {number('overtime_month_hours', 0, 744)}
              </Field>
            )}
          </ErpGrid>
          <ErpSwitch
            label="Let the overtime policy rule decide"
            hint="Needs an overtime policy rule of your own in Automation. A timesheet that rule decided uses its hours and rate in place of the daily and weekly ones here. A rate set here for days off or holidays still comes first."
            checked={value.overtime_timesheet_rule ?? false}
            disabled={disabled}
            onChange={(next) => onChange('overtime_timesheet_rule', next)}
          />
        </>
      )}
      <ErpGrid min="12rem">
        <Field
          label="Absence comes off salaries from"
          hint="Blank: off. A working day marked absent, without approved leave, costs what a day of unpaid leave does."
        >
          <TextInput
            type="date"
            disabled={disabled}
            value={value.absence_deduction_from ?? ''}
            onChange={(e) => onChange('absence_deduction_from', e.target.value)}
          />
        </Field>
        <Field
          label="Lateness comes off salaries from"
          hint="Blank: off. Counted from the start of the shift, else of the workday, once the grace minutes are over."
        >
          <TextInput
            type="date"
            disabled={disabled}
            value={value.late_deduction_from ?? ''}
            onChange={(e) => onChange('late_deduction_from', e.target.value)}
          />
        </Field>
      </ErpGrid>
      {value.late_deduction_from && (
        <StepRows
          from={MINUTES_LATE}
          legend="What being late costs"
          hint="A percent of a day of pay, by how late somebody was."
          none="No steps: the minutes missed come off, by the hours in a working day."
          addLabel="Add a late step"
          rows={value.late_deduction_steps ?? []}
          fresh={(last) => ({ from_minutes: last ? last.from_minutes + 15 : 1, day_percent: 0 })}
          disabled={disabled}
          onChange={(rows) => onChange('late_deduction_steps', rows)}
        >
          {(row, name, set) => (
            <>
              minutes, take
              <StepNumber
                label={`Percent of a day, ${name}`}
                value={row.day_percent}
                max={100}
                onChange={(day_percent) => set({ day_percent })}
              />
              % of a day
            </>
          )}
        </StepRows>
      )}
    </ErpSection>
  );
}

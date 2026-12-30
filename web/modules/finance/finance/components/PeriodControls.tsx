import type { ReactNode } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  COMPARE_MODES,
  PERIOD_PRESETS,
  rangeTitle,
  type CompareMode,
  type PeriodPreset,
} from '../lib/periods';
import type { PeriodRangeState } from './usePeriodRange';

/**
 * The period bar of a finance report: presets and the exact dates at the
 * start, what the report is compared with (and any `end` controls) at the end.
 */
export function PeriodControls({
  period,
  withCompare = true,
  print,
  end,
}: {
  readonly period: PeriodRangeState;
  readonly print?: 'params' | undefined;
  readonly withCompare?: boolean | undefined;
  /** Controls pinned to the end of the bar (a view toggle). */
  readonly end?: ReactNode;
}) {
  return (
    <ErpStack tight>
      <ErpToolbar
        label="Period controls"
        print={print}
        align="end"
        start={
          <>
            <Segments<PeriodPreset | 'custom'>
              label="Report period"
              options={PERIOD_PRESETS}
              value={period.preset ?? 'custom'}
              onChange={(value) => {
                if (value !== 'custom') period.setPreset(value);
              }}
            />
            <Field label="From" dense className="w-36">
              <TextInput
                type="date"
                value={period.range.from}
                max={period.range.to || undefined}
                onChange={(e) => period.setFrom(e.target.value)}
              />
            </Field>
            <Field label="To" dense className="w-36">
              <TextInput
                type="date"
                value={period.range.to}
                min={period.range.from || undefined}
                onChange={(e) => period.setTo(e.target.value)}
              />
            </Field>
          </>
        }
        end={
          withCompare || end ? (
            <>
              {withCompare && period.previous && (
                <span className={cn(chromeText.xs, 'mb-1.5 text-ink3')}>
                  Against {rangeTitle(period.previous.from, period.previous.to)}
                </span>
              )}
              {withCompare && (
                <Segments<CompareMode>
                  label="Compare with"
                  options={COMPARE_MODES}
                  value={period.compare}
                  onChange={period.setCompare}
                />
              )}
              {end}
            </>
          ) : undefined
        }
      />
      {period.problem && (
        <p role="alert" className={cn(chromeText.xs, 'm-0 text-bad')}>
          {period.problem}
        </p>
      )}
    </ErpStack>
  );
}

import { useId, type ReactNode } from 'react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { REPORT_RANGES } from '../lib/salesReport';
import type { ReportRangeState } from '../hooks/useReportParams';
import { InlineField } from './ReportParts';

/** The range presets, the custom days when picked, and the page's own figures at the end. */
export function ReportRangeBar({
  state,
  end,
}: {
  readonly state: ReportRangeState;
  readonly end?: ReactNode;
}) {
  const { range, draft, setDraft, draftProblem, pickRange, applyDraft } = state;
  const problemId = useId();
  const problemProps = draftProblem ? { 'aria-invalid': true, 'aria-describedby': problemId } : {};
  return (
    <ErpToolbar
      label="Report window"
      print="params"
      start={
        <>
          <Segments
            label="Report range"
            options={REPORT_RANGES}
            value={range}
            onChange={pickRange}
          />
          {range === 'custom' && (
            <form
              className="flex flex-wrap items-center gap-2"
              onSubmit={(event) => {
                event.preventDefault();
                applyDraft();
              }}
            >
              <InlineField label="From">
                <TextInput
                  type="date"
                  className="w-[9.5rem]"
                  value={draft.from}
                  max={draft.to || undefined}
                  {...problemProps}
                  onChange={(e) => setDraft((d) => ({ ...d, from: e.target.value }))}
                />
              </InlineField>
              <InlineField label="To">
                <TextInput
                  type="date"
                  className="w-[9.5rem]"
                  value={draft.to}
                  min={draft.from || undefined}
                  {...problemProps}
                  onChange={(e) => setDraft((d) => ({ ...d, to: e.target.value }))}
                />
              </InlineField>
              <Btn type="submit" variant="primary" disabled={draftProblem !== null}>
                Run report
              </Btn>
              {draftProblem && (
                <span id={problemId} className={cn(chromeText.xs, 'basis-full text-bad')}>
                  {draftProblem}
                </span>
              )}
            </form>
          )}
        </>
      }
      end={end}
    />
  );
}

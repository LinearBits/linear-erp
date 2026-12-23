import { useEffect, useRef, useState } from 'react';
import { PlayCircleIcon } from 'lucide-react';
import { Btn, chromeText, cn, ConfirmDialog, Field, TextInput } from '@linearbits/sdk/ui';
import { countOf, monthLabel } from '@erp/kit/format';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import type { DepreciationRun } from '../hooks/useDepreciationRun';
import { num } from '../lib/depreciation';
import { isMonth, runSummary } from '../lib/format';

/**
 * The period-end run: what is active and posted, the month to run through,
 * and the outcome. The run posts journals, so it asks before it starts.
 */
export function DepreciationRunPanel({
  run,
  canRun,
  activeSchedules,
  lastPosted,
  scheduleName,
  money,
}: {
  readonly run: DepreciationRun;
  readonly canRun: boolean;
  /** How many schedules are active, or null while that is not known. */
  readonly activeSchedules: number | null;
  /** The latest month posted (`YYYY-MM`), '' when nothing is, or null while that is not known. */
  readonly lastPosted: string | null;
  readonly scheduleName: (id: string | undefined) => string;
  readonly money: (value: number) => string;
}) {
  const [confirming, setConfirming] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const { result } = run;
  const postedCount = result?.posted?.length ?? 0;
  const postedTotal = (result?.posted ?? []).reduce((sum, e) => sum + num(e['amount']), 0);
  const failed = result?.failed ?? [];
  const summary = runSummary(activeSchedules, lastPosted);
  const start = () => {
    if (run.running || !activeSchedules) return;
    if (isMonth(run.month)) {
      setConfirming(true);
      return;
    }
    void run.run();
    focusFirstInvalid(formRef.current);
  };
  useEffect(() => {
    if (run.monthError) focusFirstInvalid(formRef.current);
  }, [run.monthError]);

  return (
    <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {summary && `${summary} `}The run posts every month still due through the month you pick; a
        rerun posts only what is left.
      </p>
      {canRun ? (
        <form
          ref={formRef}
          noValidate
          data-print="hide"
          onSubmit={(e) => {
            e.preventDefault();
            start();
          }}
        >
          <ErpToolbar
            label="Depreciation run"
            align="end"
            start={
              <>
                <Field label="Through" dense required className="w-40" error={run.monthError}>
                  <TextInput
                    type="month"
                    value={run.month}
                    max={run.today.slice(0, 7)}
                    onChange={(e) => run.setMonth(e.target.value)}
                  />
                </Field>
                <Btn
                  type="submit"
                  variant="primary"
                  icon={<PlayCircleIcon className="size-3.5" />}
                  loading={run.running}
                  disabled={!activeSchedules}
                >
                  {run.running ? 'Running…' : 'Run depreciation'}
                </Btn>
              </>
            }
          />
        </form>
      ) : (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Running depreciation needs schedule edit access.
        </p>
      )}
      {run.error && (
        <p role="alert" className={cn(chromeText.sm, 'text-bad')}>
          {run.error}
        </p>
      )}
      {result && (
        <div
          role="status"
          className={cn(
            chromeText.sm,
            'rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] px-2.5 py-2 text-ink2',
          )}
        >
          <p>
            Through {monthLabel(result.through ? result.through.slice(0, 7) : run.month)}:{' '}
            {countOf(postedCount, 'month')} posted,{' '}
            <span className="tabular-nums">{money(postedTotal)}</span>.
          </p>
          {failed.length > 0 && (
            <ul className="mt-1 flex flex-col gap-0.5 text-bad">
              {failed.map((f, i) => (
                <li key={`${f.schedule_id ?? ''}:${i}`}>
                  {scheduleName(f.schedule_id)}: {f.error ?? 'failed'}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      <ConfirmDialog
        open={confirming}
        title={`Run depreciation through ${monthLabel(run.month)}?`}
        body={`Posts every month still due through ${monthLabel(run.month)} for ${countOf(activeSchedules ?? 0, 'active schedule')}, each with its journal, and lowers the assets’ book values.`}
        confirmLabel="Run depreciation"
        tone="primary"
        busyLabel="Running…"
        busy={run.running}
        onConfirm={() => void run.run().finally(() => setConfirming(false))}
        onClose={() => setConfirming(false)}
      />
    </ErpStack>
  );
}

import type { ReactNode } from 'react';
import { ArrowLeftIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import type { RunState, RunStep, TemplateRun } from '../../lib/templateRun';
import { RunProgress } from './RunProgress';

export interface ActiveRun {
  readonly run: TemplateRun;
  readonly root: RunStep;
}

/**
 * The sheet both forms share: the form first, then what is being saved. A run
 * that failed keeps what was saved and offers to save only the rest.
 */
export function TemplateFormSheet({
  noun,
  title,
  subtitle,
  dirty,
  active,
  state,
  warning,
  createLabel,
  onCreate,
  onRetry,
  onEdit,
  onBack,
  onClose,
  finished,
  children,
}: {
  readonly noun: string;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly dirty: boolean;
  readonly active: ActiveRun | null;
  readonly state: RunState | null;
  readonly warning?: string | undefined;
  readonly createLabel: string;
  readonly onCreate: () => void;
  readonly onRetry: () => void;
  /** Back to the form, offered only while nothing has been saved. */
  readonly onEdit: () => void;
  readonly onBack?: (() => void) | undefined;
  readonly onClose: () => void;
  /** The buttons once everything is saved. */
  readonly finished?: ReactNode;
  readonly children: ReactNode;
}) {
  const running = state?.running ?? false;
  const started = active !== null && state !== null;
  const stuck = started && !running && !state.finished;
  return (
    <Sheet
      open
      onClose={onClose}
      title={title}
      subtitle={subtitle}
      dirty={started ? stuck : dirty}
      discardBody={
        started && state.done > 0
          ? 'What was saved stays. The rest will not be added.'
          : `The ${noun} has not been created yet.`
      }
      busy={running}
      loading={running}
      footer={
        started ? (
          state.finished ? (
            finished
          ) : (
            <>
              {stuck && state.done === 0 && (
                <Btn variant="ghost" onClick={onEdit}>
                  Change the form
                </Btn>
              )}
              <SheetCancel>Close</SheetCancel>
              <Btn variant="primary" loading={running} onClick={onRetry}>
                {running ? 'Saving' : 'Try again'}
              </Btn>
            </>
          )
        ) : (
          <>
            {warning && (
              <p role="status" className={cn(chromeText.xs, 'm-0 me-auto text-warn')}>
                {warning}
              </p>
            )}
            <SheetCancel />
            <Btn variant="primary" onClick={onCreate}>
              {createLabel}
            </Btn>
          </>
        )
      }
    >
      {started ? (
        <RunProgress root={active.root} state={state} noun={noun} />
      ) : (
        <div className="flex flex-col gap-4">
          {onBack && (
            <Btn
              size="xs"
              variant="quiet"
              className="self-start"
              icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:rotate-180" />}
              onClick={onBack}
            >
              All templates
            </Btn>
          )}
          {children}
        </div>
      )}
    </Sheet>
  );
}

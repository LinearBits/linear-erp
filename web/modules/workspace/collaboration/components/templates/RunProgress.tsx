import { CheckCircle2Icon, CircleDashedIcon, CircleXIcon, Loader2Icon } from 'lucide-react';
import { chromeText, cn, Meter } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import type { RunState, RunStep, RunStepState } from '../../lib/templateRun';

const ICON = {
  waiting: { icon: CircleDashedIcon, tone: 'text-ink3', words: 'Waiting' },
  working: {
    icon: Loader2Icon,
    tone: 'text-ink2 animate-spin motion-reduce:animate-none',
    words: 'Saving',
  },
  done: { icon: CheckCircle2Icon, tone: 'text-good', words: 'Saved' },
  failed: { icon: CircleXIcon, tone: 'text-bad', words: 'Not saved' },
} as const;

function summary(state: RunState, noun: string): string {
  const total = state.steps.length;
  if (state.finished) return `The ${noun} is ready.`;
  if (state.running) return `Saving ${state.done + 1} of ${total}`;
  const left = total - state.done;
  return state.done === 0
    ? `The ${noun} was not saved.`
    : `${countOf(state.done, 'item')} saved, ${left} still to save.`;
}

function Row({
  state,
  children,
}: {
  readonly state: RunStepState;
  readonly children: readonly RunStepState[];
}) {
  const { icon: Icon, tone, words } = ICON[state.status];
  const saved = children.filter((child) => child.status === 'done').length;
  const failed = children.filter((child) => child.status === 'failed');
  return (
    <li className="flex min-w-0 gap-2 px-2.5 py-1.5">
      <Icon aria-hidden="true" className={cn('mt-0.5 size-3.5 shrink-0', tone)} />
      <div className="min-w-0 flex-1">
        <p className={cn(chromeText.sm, 'm-0 text-ink wrap-anywhere')}>
          <span className="sr-only">{`${words}: `}</span>
          {state.step.label}
          {children.length > 0 && (
            <span className="ms-1.5 text-ink3 tabular-nums">
              {`${saved} of ${countOf(children.length, 'step')}`}
            </span>
          )}
        </p>
        {state.error && <p className={cn(chromeText.xs, 'm-0 text-bad')}>{state.error}</p>}
        {failed.map((child) => (
          <p key={child.step.id} className={cn(chromeText.xs, 'm-0 text-bad')}>
            {`${child.step.label}: ${child.error ?? 'Not saved'}`}
          </p>
        ))}
      </div>
    </li>
  );
}

/** What a run has saved, what it is saving and what failed, with the reason. */
export function RunProgress({
  root,
  state,
  noun,
}: {
  readonly root: RunStep;
  readonly state: RunState;
  readonly noun: string;
}) {
  const byId = new Map(state.steps.map((item) => [item.step.id, item]));
  const statesOf = (steps: readonly RunStep[] | undefined) =>
    (steps ?? []).flatMap((step) => byId.get(step.id) ?? []);
  const top = root.entity === 'Project' ? [root, ...(root.children ?? [])] : [root];
  const text = summary(state, noun);
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5">
        <p className={cn(chromeText.sm, 'm-0 font-medium text-ink tabular-nums')}>{text}</p>
        {/* Spoken once it settles, not at every record. */}
        <span role="status" className="sr-only">
          {state.running ? '' : text}
        </span>
        <Meter
          value={state.done}
          max={state.steps.length}
          tone={state.failed.length > 0 ? 'warn' : 'good'}
          label="Saved so far"
        />
      </div>
      <ul className="m-0 flex list-none flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0">
        {statesOf(top).map((item) => (
          <Row
            key={item.step.id}
            state={item}
            children={item.step.entity === 'Project' ? [] : statesOf(item.step.children)}
          />
        ))}
      </ul>
    </div>
  );
}

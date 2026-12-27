import { useState, type ReactNode } from 'react';
import { PlusIcon, Undo2Icon, XIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { formatList } from '@erp/kit/format';
import { sentence, TABLE_STEP, type StepLine } from '../lib/ruleSteps';
import type { StepRun } from '../lib/ruleTrials';
import { EDGE_STEPS, StepRunWords, type StepWords } from './LogicStepRuns';
import type { RuleActions } from './useLogicStudioActions';

type Question =
  | { readonly about: 'take-out' | 'put-back'; readonly step: StepLine }
  | { readonly about: 'standard' };

const KEEPS_TABLE = 'Your table stays as it is. It counts once you publish the rule.';

/** What has to be confirmed: a step the company added has no switch to bring it back. */
function questionWords(question: Question, added: readonly StepLine[]) {
  const names = formatList(added.map((step) => `“${step.title}”`));
  const goes = added.length === 1 ? 'goes' : 'go';
  const lost = added.length > 0 ? ` ${names}, which your company added, ${goes} with it.` : '';
  switch (question.about) {
    case 'take-out':
      return {
        title: `Take “${question.step.title}” out?`,
        body: `Your company added this step. Once it is out, only an earlier version of the rule brings it back. ${KEEPS_TABLE}`,
        confirmLabel: 'Take it out',
        busyLabel: 'Taking it out…',
        tone: 'danger' as const,
      };
    case 'put-back':
      return {
        title: `Put “${question.step.title}” back?`,
        body: `The standard steps are put back for it.${lost} ${KEEPS_TABLE}`,
        confirmLabel: 'Put it back',
        busyLabel: 'Putting it back…',
        tone: 'primary' as const,
      };
    case 'standard':
      return {
        title: 'Go back to the standard steps?',
        body: `The rule then works through the steps the ERP comes with.${lost} ${KEEPS_TABLE}`,
        confirmLabel: 'Go back',
        busyLabel: 'Going back…',
        tone: 'primary' as const,
      };
  }
}

const NOT_PUBLISHED = <Chip tone="warn">Not published yet</Chip>;

/** What a step does, and what the rule does without it. */
function StepText({ step }: { readonly step: StepLine }) {
  const without = sentence(step.without);
  if (step.place === 'out' && step.optional) return `Left out. ${without}`;
  return (
    <>
      <span className="block">{sentence(step.what)}</span>
      {step.optional && without && <span className="block">Without it: {without}</span>}
    </>
  );
}

/**
 * The steps a rule works through, in their order. One that may be left out has
 * a switch, which changes the draft: what runs stays as it is until the rule
 * is published. `children` is what the table's own step says.
 */
export function LogicRuleSteps({
  steps,
  changeable,
  standard,
  unpublished,
  runs,
  settling,
  actions,
  words,
  ruleWords,
  children,
}: StepWords & {
  readonly steps: readonly StepLine[];
  /** The person may change the steps, and which ones are standard is known. */
  readonly changeable: boolean;
  /** These are the steps the ERP comes with. */
  readonly standard: boolean;
  /** The types of the steps that run now and not here, or the other way round. */
  readonly unpublished: ReadonlySet<string>;
  /** What each step did in the last try. */
  readonly runs: readonly StepRun[];
  /** The rule is read again after a change. */
  readonly settling: boolean;
  readonly actions: RuleActions;
  readonly children: ReactNode;
}) {
  const [question, setQuestion] = useState<Question | null>(null);
  const added = steps.filter((step) => step.place === 'added');
  const asking = question && questionWords(question, added);
  const { running, busy } = actions;

  const switchStep = (step: StepLine, on: boolean) => {
    if (!on) void actions.leaveOut(step);
    else if (added.length > 0) setQuestion({ about: 'put-back', step });
    else void actions.putBack(step);
  };
  const confirm = async () => {
    if (!question) return;
    const done =
      question.about === 'standard'
        ? await actions.restoreSteps()
        : question.about === 'put-back'
          ? await actions.putBack(question.step)
          : await actions.leaveOut(question.step);
    if (done) setQuestion(null);
  };

  const seen = new Map<string, number>();
  let place = 0;
  return (
    <div className="flex flex-col items-start gap-2">
      <ol aria-label="Steps of the rule" className="m-0 grid w-full list-none gap-2 p-0">
        {steps.map((step) => {
          const nth = (seen.get(step.type) ?? 0) + 1;
          seen.set(step.type, nth);
          const out = step.place === 'out';
          if (!out) place += 1;
          const run = runs.find((each) => each.id === step.id);
          const switched = changeable && (step.place === 'optional' || (out && step.optional));
          const marks = (
            <>
              {step.place === 'added' && <Chip>Added by your company</Chip>}
              {out && !switched && <Chip tone={step.optional ? 'default' : 'warn'}>Left out</Chip>}
              {unpublished.has(step.type) && NOT_PUBLISHED}
            </>
          );
          return (
            <li
              key={`${step.type}:${nth}`}
              data-row-key={`${step.type}:${nth}`}
              className={cn(
                RADIUS_CTRL,
                'flex min-w-0 gap-2.5 border border-edge px-2.5 py-2',
                step.type === TABLE_STEP && 'border-accent/40',
              )}
            >
              <span
                aria-hidden="true"
                className={cn(chromeText.xs, 'erp-num mt-0.5 w-4 shrink-0 text-end text-ink3')}
              >
                {out ? '–' : place}
              </span>
              <div className="min-w-0 flex-1 space-y-1.5">
                {switched ? (
                  <ErpSwitch
                    label={
                      <span className="inline-flex flex-wrap items-center gap-2 font-medium">
                        {step.title}
                        {marks}
                      </span>
                    }
                    accessibleLabel={`${step.title}: run this step`}
                    hint={<StepText step={step} />}
                    checked={!out}
                    disabled={busy && running !== `step:${step.type}`}
                    busy={running === `step:${step.type}` || settling}
                    onChange={(on) => switchStep(step, on)}
                  />
                ) : (
                  <div>
                    <p
                      className={cn(
                        chromeText.sm,
                        'm-0 flex flex-wrap items-center gap-2 font-medium text-ink',
                      )}
                    >
                      {step.title}
                      {marks}
                    </p>
                    <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                      <StepText step={step} />
                    </p>
                  </div>
                )}
                {changeable && step.place === 'added' && (
                  <Btn
                    size="xs"
                    variant="ghost"
                    disabled={busy || settling}
                    aria-label={`Take “${step.title}” out`}
                    icon={<XIcon aria-hidden="true" className="size-3" />}
                    onClick={() => setQuestion({ about: 'take-out', step })}
                  >
                    Take it out
                  </Btn>
                )}
                {changeable && out && !step.optional && (
                  <Btn
                    size="xs"
                    disabled={busy || settling}
                    aria-label={`Put “${step.title}” back`}
                    icon={<PlusIcon aria-hidden="true" className="size-3" />}
                    onClick={() => switchStep(step, true)}
                  >
                    Put it back
                  </Btn>
                )}
                {step.type === TABLE_STEP && nth === 1 && children}
                {run && !EDGE_STEPS.has(step.type) && (
                  <div className={cn(chromeText.sm, 'border-t border-edge pt-1.5 text-ink2')}>
                    <span className="block text-ink3">In the last try</span>
                    <StepRunWords run={run} tried words={words} ruleWords={ruleWords} />
                  </div>
                )}
              </div>
            </li>
          );
        })}
      </ol>
      {changeable && !standard && (
        <Btn
          size="xs"
          variant="ghost"
          disabled={busy || settling}
          icon={<Undo2Icon aria-hidden="true" className="size-3" />}
          onClick={() => setQuestion({ about: 'standard' })}
        >
          Back to the standard steps
        </Btn>
      )}
      {asking && (
        <ConfirmDialog
          open
          {...asking}
          busy={busy}
          onConfirm={() => void confirm()}
          onClose={() => setQuestion(null)}
        />
      )}
    </div>
  );
}

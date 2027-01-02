import { useId, useRef, useState, type FormEvent } from 'react';
import { RocketIcon } from 'lucide-react';
import { Btn, Field, Notice, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpStack } from '@erp/components/PageKit';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import type { RuleProblem } from '../decision-table/ruleProblems';
import { LogicProblems } from './LogicProblems';

/**
 * Puts a rule into use: what stops it, whether somebody else has to approve
 * it, and what was changed. Work that is not saved is saved first.
 */
export function LogicPublishSheet({
  open,
  ruleKey,
  title,
  problems,
  unsaved,
  needsApproval,
  waiting,
  switchedOff,
  switching,
  busy,
  onGo,
  onSwitchOn,
  onPublish,
  onClose,
}: {
  readonly open: boolean;
  readonly ruleKey: string;
  readonly title: string;
  readonly problems: readonly RuleProblem[];
  /** The editor holds changes that are not saved. */
  readonly unsaved: boolean;
  /** Undefined while it is not known whether a second person has to approve. */
  readonly needsApproval: boolean | undefined;
  /** An earlier change of this rule still waits for approval. */
  readonly waiting: boolean;
  /** The company switched the rule off, so publishing alone does not make it decide. */
  readonly switchedOff: boolean;
  /** It is being switched on. */
  readonly switching: boolean;
  readonly busy: boolean;
  readonly onGo: (problem: RuleProblem) => void;
  /** Has the ERP ask the rule again; absent for whoever may not. */
  readonly onSwitchOn?: (() => void) | undefined;
  /** Publishes; resolves true once it is done. */
  readonly onPublish: (summary: string) => Promise<boolean>;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const [summary, setSummary] = useState('');
  // "Switch it on" goes away once it did its work.
  const parts = useRef<HTMLElement>(null);
  useFocusRescue(parts);
  const stopped = waiting || problems.some((problem) => problem.severity === 'error');
  const act = needsApproval ? 'Send for approval' : unsaved ? 'Save and publish' : 'Publish';

  const close = () => {
    setSummary('');
    onClose();
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!stopped && (await onPublish(summary))) close();
  };

  return (
    <ErpDialog
      open={open}
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <RocketIcon className="size-4" aria-hidden="true" />
        </span>
      }
      onClose={close}
      dirty={summary.trim() !== ''}
      busy={busy}
      title={`Publish ${title}`}
      subtitle="From then on it decides, everywhere it is asked."
      className="md:max-w-[min(66rem,calc(100vw-2rem))]"
      footer={
        <>
          <ErpDialogCancel />
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            disabled={stopped}
            loading={busy}
            icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
          >
            {act}
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        onSubmit={(event) => void submit(event)}
        className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)] md:divide-x md:divide-y-0 md:overflow-hidden"
      >
        <ErpStack ref={parts} className="min-w-0 p-4 sm:p-5 md:overflow-y-auto">
          {waiting && (
            <Notice
              badge="Waiting"
              badgeTone="warning"
              title="A change of this rule already waits for approval"
              description="Only one change at a time can wait. Have it approved, or take it back, then publish this one."
            >
              <ButtonLink to={erpModulePath('workflow', 'logic-changes')} variant="ghost" size="xs">
                See what waits
              </ButtonLink>
            </Notice>
          )}
          {problems.length > 0 && (
            <LogicProblems
              problems={problems}
              label="Before you publish"
              onGo={(problem) => {
                close();
                onGo(problem);
              }}
            />
          )}
          {!waiting && needsApproval && (
            <Notice
              badge="Second person"
              badgeTone="default"
              title="Somebody else has to approve it"
              description="Your company asks a second person to approve every change of a rule. What decides now keeps deciding until then."
            />
          )}
          {switchedOff && !waiting && (
            <Notice
              badge="Switched off"
              badgeTone="warning"
              title="This rule is not asked now"
              description={
                onSwitchOn
                  ? 'What you publish decides once the rule is switched on.'
                  : 'What you publish decides once somebody who may set up workflows switches the rule on.'
              }
              actions={
                onSwitchOn && (
                  <Btn size="xs" disabled={busy} loading={switching} onClick={onSwitchOn}>
                    Switch it on
                  </Btn>
                )
              }
            />
          )}
          {unsaved && !stopped && (
            <p className="m-0 text-sm text-ink2">Your changes are saved first.</p>
          )}
          <Field
            label="What did you change?"
            hint={
              needsApproval
                ? 'Whoever approves it reads this, and it stays with the version.'
                : 'It stays with the version, so you find your way back later. You can leave it empty.'
            }
          >
            <TextInput
              value={summary}
              disabled={waiting}
              placeholder="Returns are taken for 45 days instead of 30"
              onChange={(event) => setSummary(event.target.value)}
            />
          </Field>
        </ErpStack>
        <div className="min-w-0 bg-surface-75/40 p-4 sm:p-5 md:overflow-y-auto">
          <WhereUsedPanel kind="rule" id={ruleKey} title="Where it is used" compact />
        </div>
      </form>
    </ErpDialog>
  );
}

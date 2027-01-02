import { useEffect, useMemo, useRef, useState } from 'react';
import { CheckIcon, ChevronRightIcon, Undo2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextArea, useToast } from '@linearbits/sdk/ui';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { TextLink } from '../components/links';
import { ReadGate } from '../components/ReadGate';
import { RuleChangeList } from '../decision-table/RuleChangeList';
import { RuleInWords } from '../decision-table/RuleInWords';
import { broadcastAutomationChange } from '../lib/automationCatalog';
import { LOGIC_KEY } from '../lib/logicStudio';
import { decideRuleChange, type PendingRuleChange } from '../lib/logicStudioApproval';
import { knownSteps, revisionVersion } from '../lib/ruleBundle';
import { errorMessage } from '../lib/workflowApi';
import { useLogicStudioReads } from './useLogicStudioReads';

/** The change against what decides now, or the whole rule where nothing does. */
function WhatWouldChange({
  change,
  title,
}: {
  readonly change: PendingRuleChange;
  readonly title: string;
}) {
  const { bundle, guide, hook, words, running } = useLogicStudioReads(change.ruleKey, {
    versions: false,
    runs: false,
  });
  const after = useMemo(() => revisionVersion(change.content), [change.content]);
  const before = running?.version;
  const decides = !running?.example && (before?.tables.length ?? 0) > 0;
  const known = words !== undefined && (bundle.data === null || before !== undefined);
  const read = !words ? (bundle.error || !hook ? bundle : guide) : (running?.read ?? bundle);
  const afterDoc = after.tables[0]?.content;
  const beforeDoc = before && decides ? before.tables[0]?.content : undefined;
  return (
    <ReadGate read={read} ready={known} what="what would change">
      {afterDoc !== undefined && (
        <div className="mb-2">
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: change.ruleKey,
              title,
              content: afterDoc,
              contentLabel: 'Proposed',
              compareContent: beforeDoc,
              compareLabel: 'Current',
            }}
          >
            {beforeDoc !== undefined ? 'Compare on canvas' : 'View on canvas'}
          </LogicFlowButton>
        </div>
      )}
      {words &&
        (before && decides ? (
          <RuleChangeList
            before={before}
            after={after}
            words={words}
            steps={knownSteps(bundle.data)}
            same="It says the same as what decides now."
          />
        ) : (
          <ErpStack tight>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              Nothing decides here yet. This is the whole rule:
            </p>
            {after.tables.map((table) => (
              <RuleInWords key={table.id} content={table.content} words={words} />
            ))}
          </ErpStack>
        ))}
    </ReadGate>
  );
}

const DONE = {
  approve: 'Approved. It decides from now on, everywhere the rule is asked.',
  reject: 'Sent back. What decided before keeps deciding.',
  withdraw: 'Taken back. What you wrote is still in the editor.',
} as const;
type Verdict = keyof typeof DONE;

const QUESTIONS = {
  approve: {
    title: 'Approve this change?',
    body: 'It decides from then on, everywhere the rule is asked.',
    confirmLabel: 'Approve',
    busyLabel: 'Approving…',
  },
  withdraw: {
    title: 'Take this change back?',
    body: 'Nobody can approve it any more. What you wrote stays in the editor, so you can send it again.',
    confirmLabel: 'Take it back',
    busyLabel: 'Taking it back…',
  },
} as const;

/** One change of a rule that waits: what it is, what would change, and what this person may do with it. */
export function LogicWaitingChange({
  change,
  title,
  when,
  sentBy,
  mine,
  mayApprove,
  mayPublish,
  startsOpen,
}: {
  readonly change: PendingRuleChange;
  readonly title: string;
  readonly when: string;
  /** The name of who sent it, when this person may know it. */
  readonly sentBy: string | undefined;
  readonly mine: boolean;
  readonly mayApprove: boolean;
  readonly mayPublish: boolean;
  readonly startsOpen: boolean;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(startsOpen);
  const [asking, setAsking] = useState<keyof typeof QUESTIONS | null>(null);
  const [sendingBack, setSendingBack] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const allowed = mine ? mayPublish : mayApprove;
  useEffect(() => {
    if (!allowed) {
      setAsking(null);
      setSendingBack(false);
    }
  }, [allowed]);
  const question = QUESTIONS[asking ?? 'approve'];
  const sender = mine ? 'You' : sentBy;

  const decide = async (verdict: Verdict) => {
    if (submitting.current || !allowed || (verdict === 'withdraw') !== mine) return;
    submitting.current = true;
    setBusy(true);
    try {
      await decideRuleChange(change, verdict, reason);
      toast.push(DONE[verdict], 'success');
      setAsking(null);
      invalidateErpResources(LOGIC_KEY);
      broadcastAutomationChange('logic', change.ruleKey);
    } catch (err) {
      toast.push(
        err instanceof ErpApiError && err.status === 403
          ? 'You cannot decide on this change. Whoever sent it cannot approve it, and the role of the person who does must allow it.'
          : errorMessage(err, 'Could not save the decision.'),
        'error',
      );
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return (
    <li data-row-key={change.id} className="space-y-2 px-3 py-3">
      <div>
        <h3 className={cn(chromeText.sm, 'm-0 font-medium wrap-anywhere text-ink')}>
          <TextLink to={ruleStudioPath(change.ruleKey)}>{title}</TextLink>
        </h3>
        {when && <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink2')}>{when}</p>}
        <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
          {sender ? `${sender} sent it` : 'Sent'} <Timestamp value={change.submittedAt} />
        </p>
        {change.summary && (
          <p className={cn(chromeText.sm, 'm-0 mt-1 wrap-anywhere text-ink')}>“{change.summary}”</p>
        )}
      </div>
      <button
        type="button"
        tabIndex={0}
        aria-expanded={open}
        aria-label={`What would change: ${title}`}
        onClick={() => setOpen(!open)}
        className={cn(
          chromeText.sm,
          focusRing,
          'inline-flex items-center gap-1.5 rounded-[var(--radius)] text-ink2 hover:text-ink pointer-coarse:min-h-11',
        )}
      >
        <ChevronRightIcon
          aria-hidden="true"
          className={cn('size-3.5 shrink-0', open ? 'rotate-90' : 'rtl:-scale-x-100')}
        />
        What would change
      </button>
      {open && (
        <div className="ps-5">
          <WhatWouldChange change={change} title={title} />
        </div>
      )}
      {mine ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          {mayPublish && (
            <Btn
              variant="ghost"
              disabled={busy}
              icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
              onClick={() => setAsking('withdraw')}
            >
              Take it back
            </Btn>
          )}
          <span className={cn(chromeText.xs, 'text-ink3')}>
            You sent this one, so somebody else has to approve it.
          </span>
        </div>
      ) : !mayApprove ? (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          An administrator, or a person whose role may approve business rules, decides on it.
        </p>
      ) : sendingBack ? (
        <form
          className="space-y-2"
          onSubmit={(event) => {
            event.preventDefault();
            void decide('reject');
          }}
        >
          <Field label="Why does it go back?" hint="The person who sent it reads this.">
            <TextArea
              rows={3}
              autoFocus
              value={reason}
              onChange={({ target }) => setReason(target.value)}
            />
          </Field>
          <div className="flex flex-wrap items-center gap-2">
            <Btn type="submit" variant="danger" loading={busy}>
              Send it back
            </Btn>
            <Btn variant="quiet" disabled={busy} onClick={() => setSendingBack(false)}>
              Cancel
            </Btn>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            variant="good"
            disabled={busy}
            aria-label={`Approve the change of ${title}`}
            icon={<CheckIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => setAsking('approve')}
          >
            Approve
          </Btn>
          <Btn
            variant="ghost"
            disabled={busy}
            aria-label={`Send the change of ${title} back`}
            icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => setSendingBack(true)}
          >
            Send it back…
          </Btn>
        </div>
      )}
      <ConfirmDialog
        open={allowed && asking !== null && (asking === 'withdraw') === mine}
        {...question}
        tone="primary"
        busy={busy}
        onConfirm={() => void decide(asking ?? 'approve')}
        onClose={() => setAsking(null)}
      />
    </li>
  );
}

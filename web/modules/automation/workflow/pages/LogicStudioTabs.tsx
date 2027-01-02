import { useState } from 'react';
import { GitCompareIcon, HistoryIcon, PencilIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { erpModulePath } from '@erp/erpPaths';
import { TextLink } from '../components/links';
import { ReadGate, type ReadState } from '../components/ReadGate';
import { RevisionList } from '../components/RevisionList';
import { usePeopleNames } from '../components/usePeopleNames';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { RuleStep } from '../lib/ruleSteps';
import { PENDING_STATUS, type WorkflowRevision } from '../lib/workflowApi';
import { LogicRevisionDiffSheet } from './LogicRevisionDiffSheet';
import { LogicStudioDialogs, type VersionChoice } from './LogicStudioDialogs';
import type { RuleActions } from './useLogicStudioActions';

/** A version that decided before can decide again; one that was sent back never did. */
const DECIDED_BEFORE = 'superseded';

/** The versions of a rule: what each changed, writing on from one, and having one decide again. */
export function RevisionsTab({
  ruleKey,
  versions,
  read,
  words,
  steps,
  needsApproval,
  replaces,
  waiting,
  mayEdit,
  mayPublish,
  actions,
}: {
  readonly ruleKey?: string | undefined;
  /** Undefined until they are read. */
  readonly versions: readonly WorkflowRevision[] | undefined;
  readonly read: ReadState;
  readonly words: RuleVocabulary;
  /** The steps around the table that the rule has or could have. */
  readonly steps: readonly RuleStep[];
  readonly needsApproval: boolean;
  /** Something is written that writing on from a version takes the place of. */
  readonly replaces: boolean;
  /** A change waits for approval, so no other can be sent. */
  readonly waiting: boolean;
  readonly mayEdit: boolean;
  readonly mayPublish: boolean;
  readonly actions: RuleActions;
}) {
  const [compared, setCompared] = useState<WorkflowRevision | null>(null);
  const [choice, setChoice] = useState<VersionChoice | null>(null);
  const names = usePeopleNames(
    (versions ?? []).map((version) => (version.submittedByName ? undefined : version.submittedBy)),
  );
  const earlier = compared
    ? versions?.[versions.findIndex((version) => version.id === compared.id) + 1]
    : undefined;

  const buttons = (revision: WorkflowRevision) => (
    <span className="flex flex-wrap items-center gap-1.5">
      {revision.content !== undefined && (
        <Btn
          size="xs"
          variant="ghost"
          aria-label={`What version ${revision.version} changed`}
          icon={<GitCompareIcon aria-hidden="true" className="size-3" />}
          onClick={() => setCompared(revision)}
        >
          What changed
        </Btn>
      )}
      {mayEdit && (
        <Btn
          size="xs"
          variant="ghost"
          disabled={actions.busy}
          aria-label={`Write on from version ${revision.version}`}
          icon={<PencilIcon aria-hidden="true" className="size-3" />}
          onClick={() => setChoice({ to: 'edit', revision })}
        >
          Write on from it
        </Btn>
      )}
      {mayPublish && !waiting && revision.status === DECIDED_BEFORE && (
        <Btn
          size="xs"
          variant="ghost"
          disabled={actions.busy}
          aria-label={`Put version ${revision.version} back into use`}
          icon={<RotateCcwIcon aria-hidden="true" className="size-3" />}
          onClick={() => setChoice({ to: 'use', revision })}
        >
          Put it back into use
        </Btn>
      )}
      {revision.status === PENDING_STATUS && (
        <TextLink to={erpModulePath('workflow', 'logic-changes')}>See what waits</TextLink>
      )}
    </span>
  );

  return (
    <ErpSection
      id="rule-revisions"
      title="Versions"
      description="Every version that was published or sent for approval, newest first."
      count={versions?.length}
      collapsible={false}
      landmark
    >
      <ReadGate
        read={read}
        ready={versions !== undefined}
        what="the versions"
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        {versions?.length ? (
          <RevisionList revisions={versions} names={names} action={buttons} />
        ) : (
          <EmptyState
            className="py-8"
            icon={<HistoryIcon />}
            title="No version yet"
            hint="Publishing keeps a version here that you can come back to."
          />
        )}
      </ReadGate>
      <LogicRevisionDiffSheet
        ruleKey={ruleKey}
        revision={compared}
        earlier={earlier}
        words={words}
        steps={steps}
        onClose={() => setCompared(null)}
      />
      <LogicStudioDialogs
        choice={choice}
        replaces={replaces}
        needsApproval={needsApproval}
        actions={actions}
        onClose={() => setChoice(null)}
      />
    </ErpSection>
  );
}

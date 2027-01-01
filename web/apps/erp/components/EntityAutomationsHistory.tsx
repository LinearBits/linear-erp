import { useState } from 'react';
import { GitForkIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, cn, focusRing } from '@linearbits/sdk/ui';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { usePolling } from '@erp/hooks/usePolling';
import { humanize } from '@erp/kit/entity';
import { getEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ruleStudioPath, workflowRunPath, workflowRunsPath } from './automationPaths';
import { fetchRecordRuns, fetchRuleRuns, RULE_RUNS_READ, ruleDecisions } from './automationRecord';
import { ButtonLink } from './ButtonLink';
import { LogicFlowButton, LogicFlowLink } from './LogicFlowButton';
import {
  AutomationList,
  AutomationNote,
  AutomationRead,
  AutomationRow,
  AutomationSection,
} from './EntityAutomationsParts';
import { RUNS_KEY } from './EntityAutomationsWorkflows';
import { useEntityFields } from './registryContext';
import { RuleAskedBy } from './RuleAskedBy';
import { Timestamp } from './Timestamp';

const SHOWN = 6;
const LIVE_POLL_MS = 5_000;
/** A run that waits for a person or a date does so for hours or days. */
const WAITING_POLL_MS = 60_000;

/** The record with what it stores about rules; null for a type only its own app reads. */
async function readWhole(entity: string, recordId: string, signal: AbortSignal) {
  try {
    return await getEntity(entity, recordId, signal);
  } catch (err) {
    if (err instanceof ErpApiError && (err.status === 403 || err.status === 404)) return null;
    throw err;
  }
}

/** What rules decided about one record: the runs the server keeps and what the record stores. */
export function DecisionsSection({
  entity,
  recordId,
  record,
}: {
  readonly entity: string;
  readonly recordId: string;
  readonly record: object | null | undefined;
}) {
  const [all, setAll] = useState(false);
  const fields = useEntityFields(entity);
  const labelOf = (key: string) =>
    fields.find((field) => field.key === key)?.label ?? humanize(key);
  // A row of a list may leave out what the record stores about rules.
  const whole = record && 'raw_payload' in record ? record : null;
  const decisions = useErpResource(
    `${RECORD_AUTOMATION_KEY}decisions:${entity}:${recordId}`,
    async (signal) => {
      const [runs, read] = await Promise.all([
        fetchRuleRuns(entity, recordId, signal),
        whole ?? readWhole(entity, recordId, signal),
      ]);
      return { runs, read };
    },
  );
  const list = ruleDecisions(
    decisions.data?.runs ?? [],
    whole ?? decisions.data?.read,
    entity,
    labelOf,
  );
  const latest = (decisions.data?.runs.length ?? 0) >= RULE_RUNS_READ;
  const folded = !all && list.length > SHOWN;
  const rows = list.length > 0 && (
    <>
      <AutomationList label="Rule decisions">
        {(all ? list : list.slice(0, SHOWN)).map((decision) => (
          <AutomationRow
            key={decision.id}
            over={decision.when !== decision.title ? decision.when : undefined}
            title={decision.title}
            chip={
              <Chip tone={decision.tone} icon={null}>
                {decision.label}
              </Chip>
            }
            note={
              <>
                {[decision.detail, decision.version && `Decided by ${decision.version}`]
                  .filter(Boolean)
                  .join(' · ')}
                {decision.at && (
                  <span className="block">
                    <Timestamp value={decision.at} show="datetime" />
                    {decision.askedBy && (
                      <>
                        {' · '}
                        <RuleAskedBy by={decision.askedBy} />
                      </>
                    )}
                  </span>
                )}
              </>
            }
            actions={
              <span className="flex flex-wrap items-center gap-1.5">
                <LogicFlowButton
                  target={{
                    kind: 'rule',
                    id: decision.key,
                    title: decision.title,
                    subtitle: decision.when || undefined,
                    executionId: decision.id !== decision.key ? decision.id : undefined,
                    entityType: entity,
                    entityId: recordId,
                  }}
                  label={`View decision flow for ${decision.title}`}
                  icon={<GitForkIcon className="size-3" aria-hidden="true" />}
                >
                  View flow
                </LogicFlowButton>
                <ButtonLink
                  size="xs"
                  variant="quiet"
                  to={ruleStudioPath(decision.key, decision.revision > 0 ? 'revisions' : undefined)}
                  aria-label={`Open ${decision.title}`}
                  icon={<SparklesIcon className="size-3" aria-hidden="true" />}
                >
                  Open rule
                </ButtonLink>
              </span>
            }
          />
        ))}
      </AutomationList>
      {folded && (
        <Btn size="xs" variant="quiet" className="self-start" onClick={() => setAll(true)}>
          {`Show ${list.length - SHOWN} earlier`}
        </Btn>
      )}
      {latest && !folded && (
        <AutomationNote>{`These are the latest ${list.length}. There may be more.`}</AutomationNote>
      )}
    </>
  );
  return (
    <AutomationSection
      title="Decided by rules"
      count={decisions.data && !latest ? list.length : undefined}
    >
      <AutomationRead what="Rule decisions" read={decisions}>
        {() => rows || <AutomationNote>No rule decision is kept for this record.</AutomationNote>}
      </AutomationRead>
      {/* The record says who decided it even while the history cannot be read. */}
      {decisions.data === undefined && rows}
    </AutomationSection>
  );
}

/** The latest workflow runs about a record, or about any record of the type. Follows one that still runs. */
export function RunsSection({
  entity,
  records,
  recordId,
}: {
  readonly entity: string;
  /** The records in words: "sales orders". */
  readonly records: string;
  readonly recordId?: string | undefined;
}) {
  const runs = useErpResource(`${RUNS_KEY}${entity}:${recordId ?? ''}`, (signal) =>
    fetchRecordRuns(entity, recordId, signal),
  );
  const live = (runs.data?.latest ?? []).filter((run) => run.live);
  usePolling(
    live.length > 0,
    runs.reload,
    live.some((run) => run.tone === 'accent') ? LIVE_POLL_MS : WAITING_POLL_MS,
  );
  return (
    <AutomationSection
      title="Workflow runs"
      count={runs.data?.total}
      action={
        runs.data &&
        runs.data.total > runs.data.latest.length && (
          <ButtonLink size="xs" variant="quiet" to={workflowRunsPath(entity, recordId)}>
            All runs
          </ButtonLink>
        )
      }
    >
      <AutomationRead what="Workflow runs" read={runs}>
        {({ latest, total }) =>
          latest.length === 0 ? (
            <AutomationNote>
              {recordId
                ? 'No workflow has run for this record.'
                : `No workflow has run for ${records}.`}
            </AutomationNote>
          ) : (
            <>
              <AutomationList label="Workflow runs">
                {latest.map((run) => (
                  <AutomationRow
                    key={run.id}
                    title={
                      <LogicFlowLink
                        target={{
                          kind: 'workflow',
                          id: '',
                          runId: run.id,
                          title: run.name,
                        }}
                        fallbackTo={workflowRunPath(run.id)}
                        className={cn(focusRing, 'rounded-sm text-[var(--eh-ink)] hover:underline')}
                      >
                        {run.name}
                      </LogicFlowLink>
                    }
                    chip={
                      <Chip tone={run.tone} icon={null}>
                        {run.label}
                      </Chip>
                    }
                    note={
                      <>
                        {run.error && <span className="block text-bad">{run.error}</span>}
                        {!recordId && run.about && <span className="block">{run.about}</span>}
                        {run.at && <Timestamp value={run.at} show="datetime" />}
                      </>
                    }
                  />
                ))}
              </AutomationList>
              {total > latest.length && (
                <AutomationNote>{`These are the latest ${latest.length}.`}</AutomationNote>
              )}
            </>
          )
        }
      </AutomationRead>
    </AutomationSection>
  );
}

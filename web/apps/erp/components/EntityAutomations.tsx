import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ExternalLinkIcon,
  PlayIcon,
  RefreshCwIcon,
  SparklesIcon,
  WorkflowIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize, type ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import {
  fetchRuleIndex,
  fetchWorkflowIndex,
  recordDecisions,
  ruleStudioPath,
  workflowDesignerPath,
  type WorkflowIndexEntry,
} from './automationIndex';
import { ButtonLink } from './ButtonLink';
import { LoadErrorNotice } from './EntityTableBoardAndGrid';
import { Sheet } from './Sheet';

function tenantWfPath(tail: string): string | null {
  const sel = currentSelection();
  if (!sel) return null;
  return `/api/v1/workflow/tenants/${encodeURIComponent(sel.tenantId)}${tail}`;
}

/**
 * Starts `workflowId` on the entity (`executeWorkflow` validates `tenant_id`
 * and `company_id` in its body). A request the server answered without
 * queuing a run rejects with the server's reason.
 */
export async function runEntityWorkflow(
  workflowId: string,
  entity: string,
  recordId: string | undefined,
  serverCompanyId: string | undefined,
): Promise<void> {
  const sel = currentSelection();
  const companyId = sel?.companyId ?? serverCompanyId;
  if (!sel || !companyId) throw new Error('Open a company workspace first.');
  const result = await callErpFunction<{ Queued?: unknown; Errors?: unknown } | null>(
    'executeWorkflow',
    {
      tenant_id: sel.tenantId,
      company_id: companyId,
      workflow_id: workflowId,
      entity_type: entity,
      ...(recordId ? { entity_id: recordId } : {}),
    },
  );
  if (result?.Queued === false) {
    const reasons = Array.isArray(result.Errors) ? result.Errors.filter(Boolean) : [];
    throw new Error(reasons.length ? String(reasons[0]) : 'The workflow did not start.');
  }
}

const countOf = (rows: readonly unknown[] | undefined) => (rows ? ` (${rows.length})` : '');

function ListSkeleton({ label }: { readonly label: string }) {
  return <Skeleton className="h-10 w-full" ariaLabel={label} />;
}

/**
 * Contextual automations drawer mounted on every EntityTablePage: lists all
 * workflows and business rules attached to an entity type, shows recent
 * WorkflowExecution runs, and lets operators run a workflow on the entity or
 * open the React Flow designer directly.
 */
export function EntityAutomationsSheet({
  open,
  entity,
  recordId,
  recordLabel,
  record,
  onClose,
}: {
  readonly open: boolean;
  readonly entity: string;
  readonly recordId?: string | undefined;
  readonly recordLabel?: string | undefined;
  /** The open record: the rules that decided it are listed from what it stores. */
  readonly record?: ErpRecord | Readonly<Record<string, unknown>> | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const records = pluralNoun(entityNoun(entity));
  const can = useErpCan();
  const serverCompanyId = useErpBootstrap().data?.companyId;
  const [runningId, setRunningId] = useState<string | null>(null);
  // The server runs a workflow for workflow:manage only.
  const mayManage = can('workflows:manage');

  const workflows = useErpResource(open ? `entity-automations:wf:${entity}` : null, (signal) =>
    fetchWorkflowIndex(signal, entity),
  );

  // The rule catalog needs workflowlogic:view, which a workflow viewer may not have.
  const mayReadRules = can('workflowlogic:view');
  const rules = useErpResource(
    open && mayReadRules ? `entity-automations:logic:${entity}` : null,
    (signal) => fetchRuleIndex(signal, entity),
  );

  const decisions = record ? recordDecisions(record) : [];
  // Every rule, to name the ones that decided the record (not all are linked to its type).
  const allRules = useErpResource(
    open && mayReadRules && decisions.length > 0 ? 'entity-automations:logic:all' : null,
    (signal) => fetchRuleIndex(signal),
  );
  const ruleTitle = (key: string) =>
    (allRules.data ?? rules.data ?? []).find((r) => r.key === key)?.title ?? key;

  const executions = useErpResource(
    open ? `entity-automations:runs:${entity}:${recordId ?? ''}` : null,
    async (signal) => {
      const path = tenantWfPath('/executions');
      if (!path) return [] as ErpRecord[];
      const raw = unwrapData<Record<string, unknown> | null>(
        await erpRequest(path, {
          query: { entityType: entity, entityId: recordId, size: 12 },
          signal,
        }),
      );
      return Array.isArray(raw?.['executions']) ? (raw['executions'] as ErpRecord[]) : [];
    },
  );

  const runWorkflow = async (wf: WorkflowIndexEntry) => {
    setRunningId(wf.id);
    try {
      await runEntityWorkflow(wf.id, entity, recordId, serverCompanyId);
      toast.push(`Started “${wf.name}”`, 'success');
      invalidateErpResources('entity-automations:runs:');
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not start the workflow. Try again.',
        'error',
      );
    } finally {
      setRunningId(null);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={recordLabel ? `Automations · ${recordLabel}` : `Automations · ${humanize(records)}`}
      subtitle="Workflows, business rules, and recent runs for these records"
      footer={
        <>
          <Btn
            variant="quiet"
            icon={<RefreshCwIcon className="size-3.5" />}
            onClick={() => {
              workflows.reload();
              rules.reload();
              executions.reload();
            }}
          >
            Refresh
          </Btn>
          <ButtonLink
            to={erpModulePath('workflow')}
            icon={<WorkflowIcon className="size-3.5" aria-hidden="true" />}
          >
            Open Workflows
          </ButtonLink>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <section>
          <h3 className={cn(chromeText.xs, 'mb-2 font-semibold tracking-wide text-ink3 uppercase')}>
            Linked workflows{countOf(workflows.data)}
          </h3>
          {workflows.error && !workflows.data?.length ? (
            <LoadErrorNotice
              title="Linked workflows"
              error={workflows.error}
              status={workflows.errorStatus}
              onRetry={workflows.reload}
            />
          ) : !workflows.data ? (
            <ListSkeleton label="Loading linked workflows" />
          ) : workflows.data.length === 0 ? (
            <EmptyState
              className="py-5"
              icon={<WorkflowIcon />}
              title={`No workflows for ${records} yet`}
              hint="Create one under Automation → Workflows to act when a record changes."
            />
          ) : (
            <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel">
              {workflows.data.map((wf) => (
                <li key={wf.id} className="flex items-center justify-between gap-2 px-3 py-2">
                  <div className="min-w-0">
                    <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{wf.name}</p>
                    <div className="mt-0.5 flex items-center gap-1.5">
                      <Chip tone={wf.enabled ? 'good' : 'muted'} icon={null}>
                        {wf.enabled ? 'Active' : 'Paused'}
                      </Chip>
                      <span className={cn(chromeText.xs, 'text-ink3')}>
                        {humanize(wf.trigger.replaceAll('.', ' '))}
                      </span>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    {mayManage && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={runningId === wf.id}
                        icon={<PlayIcon className="size-3" />}
                        onClick={() => void runWorkflow(wf)}
                      >
                        Run
                      </Btn>
                    )}
                    <ButtonLink
                      size="xs"
                      to={workflowDesignerPath(wf.id)}
                      icon={<ExternalLinkIcon className="size-3" aria-hidden="true" />}
                    >
                      Edit
                    </ButtonLink>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>

        {record && (
          <section aria-label="Decisions on this record">
            <h3
              className={cn(chromeText.xs, 'mb-2 font-semibold tracking-wide text-ink3 uppercase')}
            >
              Decided by rules ({decisions.length})
            </h3>
            {decisions.length === 0 ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                No published business rule decided anything on this record; the built-in defaults
                applied.
              </p>
            ) : (
              <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel">
                {decisions.map((decision) => (
                  <li
                    key={decision.key}
                    className="flex items-center justify-between gap-2 px-3 py-2"
                  >
                    <div className="min-w-0">
                      <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                        {ruleTitle(decision.key)}
                      </p>
                      <p
                        className={cn(
                          chromeText.xs,
                          'flex flex-wrap items-center gap-1.5 text-ink3',
                        )}
                      >
                        {decision.outcome && (
                          <span className="font-medium text-ink2">
                            {humanize(decision.outcome)}
                          </span>
                        )}
                        <span>
                          {decision.source === 'tenant'
                            ? 'Workspace rule'
                            : decision.revision > 0
                              ? `Company rule v${decision.revision}`
                              : 'Company rule'}
                        </span>
                      </p>
                    </div>
                    <ButtonLink
                      size="xs"
                      className="shrink-0"
                      to={ruleStudioPath(
                        decision.key,
                        decision.revision > 0 ? 'revisions' : undefined,
                      )}
                      icon={<SparklesIcon className="size-3" aria-hidden="true" />}
                    >
                      Open rule
                    </ButtonLink>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}

        {mayReadRules && (
          <section>
            <h3
              className={cn(chromeText.xs, 'mb-2 font-semibold tracking-wide text-ink3 uppercase')}
            >
              Business rules{countOf(rules.data)}
            </h3>
            {rules.error && !rules.data?.length ? (
              <LoadErrorNotice
                title="Business rules"
                error={rules.error}
                status={rules.errorStatus}
                onRetry={rules.reload}
              />
            ) : !rules.data ? (
              <ListSkeleton label="Loading business rules" />
            ) : rules.data.length === 0 ? (
              <p
                className={cn(chromeText.xs, 'text-ink3')}
              >{`No business rules for ${records}.`}</p>
            ) : (
              <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel">
                {rules.data.map((rule) => (
                  <li key={rule.key} className="flex items-center justify-between gap-2 px-3 py-2">
                    <div className="min-w-0">
                      <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                        {rule.title}
                      </p>
                      {rule.description && (
                        <p className={cn(chromeText.xs, 'truncate text-ink3')}>
                          {rule.description}
                        </p>
                      )}
                    </div>
                    <ButtonLink
                      size="xs"
                      className="shrink-0"
                      to={ruleStudioPath(rule.key)}
                      icon={<SparklesIcon className="size-3" aria-hidden="true" />}
                    >
                      Open rule
                    </ButtonLink>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}

        <section>
          <h3 className={cn(chromeText.xs, 'mb-2 font-semibold tracking-wide text-ink3 uppercase')}>
            Recent runs{countOf(executions.data)}
          </h3>
          {executions.error && !executions.data?.length ? (
            <LoadErrorNotice
              title="Recent runs"
              error={executions.error}
              status={executions.errorStatus}
              onRetry={executions.reload}
            />
          ) : !executions.data ? (
            <ListSkeleton label="Loading recent runs" />
          ) : executions.data.length === 0 ? (
            <p className={cn(chromeText.xs, 'text-ink3')}>No recent runs.</p>
          ) : (
            <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel">
              {executions.data.map((run) => {
                const status = String(run['status'] ?? 'unknown').toLowerCase();
                return (
                  <li
                    key={String(run.id)}
                    className="flex items-center justify-between gap-2 px-3 py-2"
                  >
                    <div className="min-w-0">
                      <Link
                        to={erpModulePath(
                          'workflow',
                          `executions/${encodeURIComponent(String(run.id))}`,
                        )}
                        className={cn(
                          chromeText.xs,
                          'block truncate text-[var(--eh-ink)] hover:underline',
                        )}
                      >
                        {[
                          String(run['workflowName'] ?? '') || 'Workflow run',
                          formatDateTime(run['startedAt']),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </Link>
                      {String(run['error'] ?? '') && (
                        <p className={cn(chromeText.xs, 'truncate text-bad')}>
                          {String(run['error'])}
                        </p>
                      )}
                    </div>
                    <Chip
                      tone={status === 'completed' ? 'good' : status === 'error' ? 'bad' : 'warn'}
                      icon={null}
                    >
                      {humanize(status)}
                    </Chip>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>
    </Sheet>
  );
}

/**
 * An "Automations" button for a record's own page (a sales document, a
 * profile): it opens the same sheet the entity tables open, with the
 * workflows and rules for the record's type, the rules that decided this
 * record, and its recent runs.
 */
export function RecordAutomationsButton({
  entity,
  recordId,
  recordLabel,
  record,
}: {
  readonly entity: string;
  readonly recordId?: string | undefined;
  readonly recordLabel?: string | undefined;
  readonly record?: ErpRecord | Readonly<Record<string, unknown>> | undefined;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Btn
        variant="ghost"
        icon={<WorkflowIcon aria-hidden="true" className="size-3.5" />}
        title="Workflows, business rules and runs for this record"
        onClick={() => setOpen(true)}
      >
        Automations
      </Btn>
      {/* Mounted only while open: the page pays nothing for it until asked. */}
      {open && (
        <EntityAutomationsSheet
          open
          entity={entity}
          recordId={recordId}
          recordLabel={recordLabel}
          record={record}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

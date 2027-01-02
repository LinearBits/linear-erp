import { ArrowUpRightIcon, WorkflowIcon } from 'lucide-react';
import { Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { useModuleTitle } from '@erp/components/registryContext';
import { pluralNoun } from '@erp/kit/actionRules';
import { erpModulePath } from '@erp/erpPaths';
import { dependenciesKey, fetchDependencies, type DependencyKind } from '@erp/hooks/automationSync';

/** Rules of the company's own tables belong to no app: only a workflow uses them. */
const NO_APP = new Set(['', 'custom', 'system']);

/**
 * Shows every workflow that depends on the given rule, decision table, edge
 * function, entity, or module, and for a rule that an app checks by itself
 * which app does, and for which records.
 */
export function WhereUsedPanel({
  kind,
  id,
  title = 'Where used',
  compact = false,
}: {
  readonly kind: DependencyKind;
  readonly id: string;
  readonly title?: string | undefined;
  readonly compact?: boolean | undefined;
}) {
  const key = id ? dependenciesKey(kind, id) : '';
  const moduleTitle = useModuleTitle();
  const impact = useErpResource(key, (signal) =>
    id ? fetchDependencies(kind, id, signal) : Promise.resolve(null),
  );

  if (!id) return null;

  const workflows = impact.data?.workflows ?? [];
  const entities = impact.data?.entities ?? [];
  const app = impact.data?.module ?? '';
  const checkedByApp = !NO_APP.has(app);

  return (
    <section
      aria-label={title}
      className={cn(RADIUS_CTRL, 'border border-edge bg-panel2/50', compact ? 'p-2.5' : 'p-3')}
    >
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <h3 className={cn(chromeText.xs, 'font-medium tracking-wide text-ink3 uppercase')}>
          {title}
        </h3>
        {impact.data && (
          <Chip tone={workflows.length > 0 ? 'accent' : 'default'} icon={null}>
            {workflows.length} {workflows.length === 1 ? 'workflow' : 'workflows'}
          </Chip>
        )}
      </div>

      {(checkedByApp || entities.length > 0) && (
        <p className={cn(chromeText.xs, 'mb-2 text-ink2')}>
          {checkedByApp ? `The ${moduleTitle(app)} app checks this rule` : 'Checked'}
          {entities.length > 0 && (
            <>
              {' for: '}
              <span className="text-ink">
                {entities.map((entity) => pluralNoun(entityNoun(entity))).join(', ')}
              </span>
            </>
          )}
        </p>
      )}

      {!impact.data && !impact.error && (
        <p className={cn(chromeText.xs, 'text-ink3')}>Checking references…</p>
      )}
      {impact.error && (
        <LoadFailed quiet what="what uses this" error={impact.error} onRetry={impact.reload} />
      )}
      {impact.data && workflows.length === 0 && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {checkedByApp
            ? 'No workflow uses it as well.'
            : `No workflow uses this ${kind.replace('_', ' ')} yet.`}
        </p>
      )}
      {workflows.length > 0 && (
        <ul className="flex flex-col gap-1.5">
          {workflows.map((wf) => (
            <li
              key={wf.workflowId}
              className={cn(
                RADIUS_CTRL,
                'flex flex-wrap items-center justify-between gap-2 border border-edge bg-panel px-2.5 py-1.5',
              )}
            >
              <div className="flex min-w-0 items-center gap-1.5">
                <WorkflowIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                  {wf.name}
                </span>
                {wf.inPublished && (
                  <Chip tone={wf.enabled ? 'good' : 'default'} icon={null}>
                    {wf.enabled ? 'Live' : 'Published · off'}
                  </Chip>
                )}
                {wf.inDraft && !wf.inPublished && (
                  <Chip tone="warn" icon={null}>
                    Draft
                  </Chip>
                )}
              </div>
              <span className="flex items-center gap-1">
                <LogicFlowButton
                  target={{ kind: 'workflow', id: wf.workflowId, title: wf.name }}
                  label={`View flow for ${wf.name}`}
                >
                  View flow
                </LogicFlowButton>
                <ButtonLink
                  to={erpModulePath('workflow', `canvas/${encodeURIComponent(wf.workflowId)}`)}
                  variant="quiet"
                  icon={<ArrowUpRightIcon aria-hidden="true" className="size-3" />}
                >
                  Open
                </ButtonLink>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

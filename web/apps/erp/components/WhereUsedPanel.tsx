import { ArrowUpRightIcon, WorkflowIcon } from 'lucide-react';
import { Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useModuleTitle } from '@erp/components/registryContext';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun } from '@erp/kit/entity';
import { erpModulePath } from '@erp/erpPaths';
import { dependenciesKey, fetchDependencies, type DependencyKind } from '@erp/hooks/automationSync';

/**
 * Shows every workflow (and, for built-in business rules, ERP module & entity
 * records) that depends on the given rule, decision table, edge function,
 * entity, or module.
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
  const moduleName = impact.data?.module ?? '';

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

      {entities.length > 0 && (
        <p className={cn(chromeText.xs, 'mb-2 text-ink2')}>
          Checked{moduleName ? ` by the ${moduleTitle(moduleName)} app` : ''} for{' '}
          <span className="text-ink">
            {entities.map((entity) => pluralNoun(entityNoun(entity))).join(', ')}
          </span>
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
          No workflows use this {kind.replace('_', ' ')} yet.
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
              <ButtonLink
                to={erpModulePath('workflow', `canvas/${encodeURIComponent(wf.workflowId)}`)}
                variant="quiet"
                icon={<ArrowUpRightIcon aria-hidden="true" className="size-3" />}
              >
                Open
              </ButtonLink>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

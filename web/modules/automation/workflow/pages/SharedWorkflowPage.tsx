import { useParams } from 'react-router-dom';
import { EyeIcon, Link2OffIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { formatCount } from '@erp/kit/format';
import { getSharedWorkflow } from '../lib/sharing';
import { stepSummary } from '../lib/stepWords';
import { KIND_VISUALS, stepIcon, stepKindLabel } from '../components/visuals';

/** The server answered that the link opens nothing (rather than failing to answer). */
const linkDead = (status: number | null) => status !== null && status >= 400 && status < 500;

/**
 * `/erp/workflow/shared/:token`: a workflow someone shared by link, read
 * only (linear-erp WorkflowShare): its steps in order from the trigger, each
 * with what it is set to do and where it leads.
 */
export default function SharedWorkflowPage() {
  const { token = '' } = useParams();
  const shared = useErpResource(
    token ? `workflow:shared:${token}` : null,
    (signal) => getSharedWorkflow(token, signal),
    { unscoped: true },
  );
  const view = shared.data;

  if (!view) {
    return (
      <ErpPage size="full" icon={EyeIcon} eyebrow="Workflows" title="Shared workflow">
        {shared.error && linkDead(shared.errorStatus) ? (
          <EmptyState
            icon={<Link2OffIcon />}
            title="This link does not open a workflow"
            hint="It may have been turned off, have expired, or the workflow is no longer public. Ask whoever shared it for a new link."
            action={
              <ButtonLink to={erpModulePath('workflow')} variant="ghost">
                Go to workflows
              </ButtonLink>
            }
          />
        ) : shared.error ? (
          <LoadFailed
            title="The shared workflow could not be opened"
            error={shared.error}
            onRetry={shared.reload}
          />
        ) : (
          <ErpLoading label="Opening the shared workflow" />
        )}
      </ErpPage>
    );
  }

  return (
    <ErpPage
      size="full"
      icon={EyeIcon}
      eyebrow="Shared workflow"
      title={view.name}
      description={view.description || 'Shared read only. Nothing here can be changed or run.'}
    >
      <div className="mx-auto flex w-full max-w-2xl flex-col gap-1">
        {view.steps.length === 0 ? (
          <EmptyState
            icon={<EyeIcon />}
            title="This workflow has no steps yet"
            action={
              <ButtonLink to={erpModulePath('workflow')} variant="ghost">
                Go to workflows
              </ButtonLink>
            }
          />
        ) : (
          <ol aria-label="Steps" className="flex flex-col gap-2">
            {view.steps.map((step, index) => {
              const Icon = stepIcon(step.kind, step.data);
              const summary = stepSummary(step.kind, step.data);
              return (
                <li
                  key={step.id}
                  className="flex items-start gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5"
                >
                  <span
                    aria-hidden="true"
                    className={cn(
                      RADIUS_CTRL,
                      'grid size-8 shrink-0 place-items-center',
                      KIND_VISUALS[step.kind].tile,
                    )}
                  >
                    <Icon className="size-4" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {`${formatCount(index + 1)}. ${stepKindLabel(step.kind, step.data)}`}
                    </span>
                    <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                      {step.title}
                    </span>
                    {summary && (
                      <span className={cn(chromeText.xs, 'block text-ink2')}>{summary}</span>
                    )}
                    {step.next.length > 0 && (
                      <span className={cn(chromeText.xs, 'mt-1 block text-ink3')}>
                        {`Then: ${step.next.join(', ')}`}
                      </span>
                    )}
                  </span>
                </li>
              );
            })}
          </ol>
        )}
      </div>
    </ErpPage>
  );
}

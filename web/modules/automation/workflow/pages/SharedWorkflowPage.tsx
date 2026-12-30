import { useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { EyeIcon, Link2OffIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { matchTerms } from '@erp/kit/termSearch';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { formatCount, showingOf } from '@erp/kit/format';
import { getSharedWorkflow, type SharedWorkflow } from '../lib/sharing';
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
  const error = shared.lastError ?? shared.error;
  const expired = Boolean(error && linkDead(shared.lastErrorStatus ?? shared.errorStatus));
  const view = expired ? undefined : shared.data;

  if (!view) {
    return (
      <ErpPage size="full" icon={EyeIcon} eyebrow="Workflows" title="Shared workflow">
        {expired ? (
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
        ) : error ? (
          <LoadFailed
            title="The shared workflow could not be opened"
            error={error}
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
      actions={
        <RefreshButton
          loading={shared.loading}
          onClick={shared.reload}
          updatedAt={shared.updatedAt}
        />
      }
    >
      <div className="mx-auto flex w-full max-w-2xl flex-col gap-1">
        {error && (
          <LoadFailed
            title="Could not refresh this workflow"
            error={error}
            onRetry={shared.reload}
          />
        )}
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
          <SharedSteps key={token} steps={view.steps} />
        )}
      </div>
    </ErpPage>
  );
}

function SharedSteps({ steps }: { readonly steps: SharedWorkflow['steps'] }) {
  const [query, setQuery] = useState('');
  const [compact, setCompact] = useState(false);
  const list = useRef<HTMLOListElement>(null);
  const matches = matchTerms(query);
  const visible = steps.flatMap((step, index) => {
    const summary = stepSummary(step.kind, step.data);
    const label = stepKindLabel(step.kind, step.data);
    return matches(step.title, label, summary) ? [{ step, index, summary, label }] : [];
  });
  const jump = (index: number) => {
    setQuery('');
    requestAnimationFrame(() => {
      const target = list.current?.querySelector<HTMLElement>(`[data-step="${index}"]`);
      target?.focus({ preventScroll: true });
      target?.scrollIntoView?.({ block: 'nearest' });
    });
  };
  const titles = steps.map((step) => step.title);
  return (
    <>
      <ErpToolbar
        label="Review steps"
        start={
          <SearchField
            value={query}
            onChange={setQuery}
            label="Search steps"
            placeholder="Step name or action"
          />
        }
        end={
          <>
            <span className={cn(chromeText.xs, 'text-ink3')} role="status">
              {showingOf(visible.length, steps.length, 'step')}
            </span>
            <ErpSwitch checked={compact} onChange={setCompact} label="Compact view" />
          </>
        }
      />
      {visible.length === 0 ? (
        <NoMatches
          title="No matching steps"
          hint="Try another step or action."
          onClear={() => setQuery('')}
        />
      ) : (
        <ol ref={list} aria-label="Steps" className="flex flex-col gap-2">
          {visible.map(({ step, index, summary, label }) => {
            const Icon = stepIcon(step.kind, step.data);
            return (
              <li
                key={step.id}
                data-step={index}
                tabIndex={-1}
                className={cn(
                  focusRing,
                  'flex items-start gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5',
                )}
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
                    {`${formatCount(index + 1)}. ${label}`}
                  </span>
                  <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                    {step.title}
                  </span>
                  {summary && !compact && (
                    <span className={cn(chromeText.xs, 'block text-ink2')}>{summary}</span>
                  )}
                  {step.next.length > 0 && (
                    <span className={cn(chromeText.xs, 'mt-1 block text-ink3')}>
                      Then:{' '}
                      {step.next.map((name, position) => {
                        const target = titles.indexOf(name);
                        return (
                          <span key={position}>
                            {position > 0 && ', '}
                            {target >= 0 && target === titles.lastIndexOf(name) ? (
                              <button
                                tabIndex={0}
                                type="button"
                                className={cn(focusRing, 'text-[var(--eh-ink)] underline')}
                                onClick={() => jump(target)}
                              >
                                {name}
                              </button>
                            ) : (
                              name
                            )}
                          </span>
                        );
                      })}
                    </span>
                  )}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </>
  );
}

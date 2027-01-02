import { useCallback, useMemo, useState } from 'react';
import { ArrowLeftIcon, ExternalLinkIcon, GitForkIcon, WorkflowIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpDialog } from '@erp/components/ErpDialog';
import { logicFlowFallbackPath } from '@erp/components/LogicFlowButton';
import {
  LogicFlowContext,
  type LogicFlowApi,
  type LogicFlowDialogProps,
  type LogicFlowTarget,
} from '@erp/components/logicFlowContext';
import { LogicFlowRuleView } from './LogicFlowRuleView';
import { WorkflowFlowViewer } from './WorkflowFlowViewer';

const KIND_BADGE: Readonly<Record<LogicFlowTarget['kind'], string>> = {
  rule: 'Business rule',
  table: 'Decision tree',
  workflow: 'Workflow',
};

/**
 * Centered cockpit dialog displaying the real interactive decision tree, logic
 * pipeline, or workflow canvas right over the current ERP screen. Supports a
 * breadcrumb drill-down stack (e.g. Workflow → Business rule step → Decision tree).
 */
export default function LogicFlowDialog({
  stack,
  onPush,
  onPop,
  onJump,
  onClose,
}: LogicFlowDialogProps) {
  const active = stack[stack.length - 1];
  const [metaByIndex, setMetaByIndex] = useState<
    Readonly<Record<string, { readonly title: string; readonly subtitle?: string }>>
  >({});
  const [dirty, setDirty] = useState(false);

  const activeKey = active ? `${stack.length - 1}:${active.kind}:${active.id}` : '';
  const handleMeta = useCallback(
    (meta: { readonly title: string; readonly subtitle?: string }) => {
      if (!activeKey) return;
      setMetaByIndex((prev) => {
        const cur = prev[activeKey];
        if (cur?.title === meta.title && cur?.subtitle === meta.subtitle) return prev;
        return { ...prev, [activeKey]: meta };
      });
    },
    [activeKey],
  );

  const scopedFlow = useMemo<LogicFlowApi>(
    () => ({
      available: true,
      openLogicFlow: onPush,
      pushLogicFlow: onPush,
      closeLogicFlow: onClose,
    }),
    [onClose, onPush],
  );

  if (!active) return null;
  const meta = metaByIndex[activeKey];
  const title = meta?.title || active.title || active.id;
  const subtitle = meta?.subtitle ?? active.subtitle ?? KIND_BADGE[active.kind];
  const Icon = active.kind === 'workflow' ? WorkflowIcon : GitForkIcon;
  const fallback = logicFlowFallbackPath(active);

  return (
    <ErpDialog
      open
      onClose={onClose}
      size="xlarge"
      padded={false}
      dirty={dirty}
      discardBody="Discard your unsaved changes to this rule?"
      className="h-[min(90vh,56rem)] md:max-w-[min(86rem,calc(100vw-2rem))]"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <Icon className="size-4" aria-hidden="true" />
        </span>
      }
      title={title}
      subtitle={subtitle}
      headerActions={
        <div className="flex items-center gap-1.5">
          {stack.length > 1 && (
            <Btn
              size="xs"
              variant="quiet"
              icon={<ArrowLeftIcon className="size-3 rtl:rotate-180" aria-hidden="true" />}
              onClick={onPop}
            >
              Back
            </Btn>
          )}
          <ButtonLink
            size="xs"
            variant="ghost"
            to={fallback}
            onClick={onClose}
            icon={<ExternalLinkIcon className="size-3" aria-hidden="true" />}
          >
            {active.kind === 'workflow'
              ? active.runId
                ? 'Open run'
                : 'Open designer'
              : 'Open studio'}
          </ButtonLink>
        </div>
      }
    >
      {stack.length > 1 && (
        <nav
          aria-label="Logic flow trail"
          className="flex flex-wrap items-center gap-1 border-b border-edge bg-panel2/60 px-4 py-1.5"
        >
          {stack.map((item, index) => {
            const key = `${index}:${item.kind}:${item.id}`;
            const label = metaByIndex[key]?.title || item.title || item.id;
            const current = index === stack.length - 1;
            return (
              <span key={key} className="inline-flex items-center gap-1">
                {index > 0 && <span className={cn(chromeText.xs, 'text-ink3')}>/</span>}
                <button
                  tabIndex={current ? -1 : 0}
                  type="button"
                  disabled={current}
                  aria-current={current ? 'page' : undefined}
                  onClick={() => onJump(index)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'rounded px-1.5 py-0.5',
                    current ? 'font-semibold text-ink' : 'text-ink2 hover:bg-panel2 hover:text-ink',
                  )}
                >
                  {label}
                </button>
              </span>
            );
          })}
        </nav>
      )}
      <LogicFlowContext.Provider value={scopedFlow}>
        {active.kind === 'workflow' ? (
          <WorkflowFlowViewer
            key={`${stack.length}:${active.id}:${active.runId ?? ''}`}
            target={active}
            onPush={onPush}
            onResolvedMeta={handleMeta}
          />
        ) : (
          <LogicFlowRuleView
            key={`${stack.length}:${active.kind}:${active.id}:${active.executionId ?? ''}`}
            target={active}
            onResolvedMeta={handleMeta}
            onDirtyChange={setDirty}
          />
        )}
      </LogicFlowContext.Provider>
    </ErpDialog>
  );
}

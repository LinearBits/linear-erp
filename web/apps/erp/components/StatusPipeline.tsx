import { CheckIcon } from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpEntityAction, ErpEntityField, ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { recordStatus } from '@erp/kit/entity';

export interface StatusPipelineStep {
  readonly key: string;
  readonly label: string;
  readonly onClick?: (() => void) | undefined;
  readonly disabled?: boolean | undefined;
}

/**
 * Compact Odoo-style horizontal status progression bar for record detail headers
 * (ported from archived linear-erp `status-pipeline.tsx`). Completed stages show
 * a check indicator, the active stage is highlighted in the module hue, and
 * clickable stages invoke the matching lifecycle transition.
 */
export function StatusPipeline({
  steps,
  currentStep,
  label = 'Record status progression',
  className,
}: {
  readonly steps: readonly StatusPipelineStep[];
  readonly currentStep: string;
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (steps.length < 2) return null;
  const currentIdx = steps.findIndex(
    (step) => step.key.toLowerCase() === currentStep.toLowerCase(),
  );

  return (
    <div role="group" aria-label={label} className={cn('erp-pipeline mb-2.5', className)}>
      {steps.map((step, index) => {
        const isCurrent = index === currentIdx;
        const isDone = currentIdx >= 0 && index < currentIdx;
        const state = isCurrent ? 'current' : isDone ? 'done' : 'upcoming';
        const clickable = Boolean(step.onClick) && !step.disabled && !isCurrent;

        if (clickable) {
          return (
            <button
              tabIndex={0}
              key={step.key}
              type="button"
              data-state={state}
              onClick={step.onClick}
              title={`Move to ${step.label}`}
              className={cn('erp-pipeline__step', focusRing)}
            >
              {isDone && <CheckIcon aria-hidden="true" className="size-3 shrink-0" />}
              <span>{step.label}</span>
            </button>
          );
        }

        return (
          <span
            key={step.key}
            data-state={state}
            aria-current={isCurrent ? 'step' : undefined}
            className="erp-pipeline__step"
          >
            {isDone && <CheckIcon aria-hidden="true" className="size-3 shrink-0" />}
            <span>{step.label}</span>
          </span>
        );
      })}
    </div>
  );
}

const TERMINAL_SIDE_STATUSES = new Set(['cancelled', 'canceled', 'void', 'voided', 'rejected']);

/**
 * Derives interactive pipeline steps from an entity surface's status field and
 * currently eligible actions. Side-branch terminal statuses (cancelled/voided)
 * stay out of the main progression unless the record is currently in that state.
 */
export function buildEntityStatusPipeline({
  surface,
  record,
  eligibleActions,
  busy,
  onStartAction,
}: {
  readonly surface: ErpEntitySurface;
  readonly record: ErpRecord;
  readonly eligibleActions: readonly ErpEntityAction[];
  readonly busy: boolean;
  readonly onStartAction?: ((record: ErpRecord, action: ErpEntityAction) => void) | undefined;
}): { readonly steps: readonly StatusPipelineStep[]; readonly current: string } | null {
  const statusKey = surface.statusField ?? 'status';
  const field: ErpEntityField | undefined = surface.fields.find((f) => f.key === statusKey);
  if (!field || field.type !== 'enum' || !field.options || field.options.length < 2) {
    return null;
  }
  const current = recordStatus(surface, record);
  if (!current) return null;

  const visibleOptions = field.options.filter((opt) => {
    const lower = opt.value.toLowerCase();
    return lower === current || !TERMINAL_SIDE_STATUSES.has(lower);
  });
  if (visibleOptions.length < 2) return null;

  const matchAction = (targetValue: string, targetLabel: string): ErpEntityAction | undefined => {
    const valLower = targetValue.toLowerCase();
    const lblLower = targetLabel.toLowerCase();
    return eligibleActions.find((action) => {
      const idLower = action.id.toLowerCase();
      const actionLabel = action.label.toLowerCase();
      return (
        idLower === valLower ||
        // "cancel-approved" cancels an approved order: a destructive action's id
        // names where it starts from as often as where it leads.
        (!action.danger &&
          (idLower.endsWith(`_${valLower}`) || idLower.endsWith(`-${valLower}`))) ||
        actionLabel === lblLower ||
        actionLabel.includes(lblLower)
      );
    });
  };

  const steps: StatusPipelineStep[] = visibleOptions.map((opt) => {
    const action = onStartAction ? matchAction(opt.value, opt.label) : undefined;
    return {
      key: opt.value,
      label: opt.label,
      disabled: busy,
      onClick: action && onStartAction ? () => onStartAction(record, action) : undefined,
    };
  });

  return { steps, current };
}

import {
  type ComponentProps,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { Link } from 'react-router-dom';
import { GitForkIcon } from 'lucide-react';
import { Btn, Button, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useAutomationAccess } from './automationAccess';
import { ruleStudioPath, workflowDesignerPath, workflowRunPath } from './automationPaths';
import { useLogicFlow, type LogicFlowTarget } from './logicFlowContext';

/** True for plain unmodified left-click that should open the in-place dialog instead of opening a new tab. */
export function isPlainDialogClick(event: MouseEvent<HTMLElement>): boolean {
  return (
    event.button === 0 &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey &&
    !event.defaultPrevented
  );
}

/** Fallback route when a user Cmd/Ctrl-clicks or when rendered outside `LogicFlowHost`. */
export function logicFlowFallbackPath(target: LogicFlowTarget): string {
  switch (target.kind) {
    case 'workflow':
      return target.runId ? workflowRunPath(target.runId) : workflowDesignerPath(target.id);
    case 'rule':
      return ruleStudioPath(
        target.id,
        target.initialTab === 'try'
          ? 'simulator'
          : target.initialTab === 'history'
            ? 'executions'
            : target.initialTab === 'versions'
              ? 'revisions'
              : undefined,
      );
    case 'table':
      return `${erpModulePath('workflow', 'logic-studio')}?${new URLSearchParams({ id: target.id }).toString()}`;
  }
}

export function canOpenLogicFlowTarget(
  target: Pick<LogicFlowTarget, 'kind'>,
  access: { readonly rules: boolean; readonly workflows: boolean },
): boolean {
  return target.kind === 'workflow' ? access.workflows : access.rules;
}

/**
 * Anchor that opens the Logic Flow & Decision Tree canvas dialog on plain click
 * while preserving the real `href` for Cmd/Ctrl/middle-click and isolated tests.
 */
export function LogicFlowLink({
  target,
  fallbackTo,
  className,
  title,
  'aria-label': ariaLabel,
  children,
}: {
  readonly target: LogicFlowTarget;
  readonly fallbackTo?: string | undefined;
  readonly className?: string | undefined;
  readonly title?: string | undefined;
  readonly 'aria-label'?: string | undefined;
  readonly children: ReactNode;
}) {
  const { available, openLogicFlow } = useLogicFlow();
  const to = fallbackTo ?? logicFlowFallbackPath(target);
  return (
    <Link
      to={to}
      title={title}
      aria-label={ariaLabel}
      className={className}
      onClick={(event) => {
        if (!available || !isPlainDialogClick(event)) return;
        event.preventDefault();
        openLogicFlow(target);
      }}
    >
      {children}
    </Link>
  );
}

/**
 * Button that opens the interactive Logic Flow canvas dialog for a business
 * rule, decision table, or workflow. Hidden automatically when the viewer lacks
 * permission to view that target unless `ignoreAccess` is true.
 */
export function LogicFlowButton({
  target,
  size = 'xs',
  variant = 'ghost',
  icon,
  children = 'View flow',
  label,
  title,
  className,
  ignoreAccess = false,
  push = false,
}: {
  readonly target: LogicFlowTarget;
  readonly size?: ComponentProps<typeof Btn>['size'] | undefined;
  readonly variant?: ComponentProps<typeof Btn>['variant'] | undefined;
  readonly icon?: ReactNode;
  readonly children?: ReactNode;
  readonly label?: string | undefined;
  readonly title?: string | undefined;
  readonly className?: string | undefined;
  readonly ignoreAccess?: boolean | undefined;
  /** When true, pushes onto an already-open dialog stack so Back returns. */
  readonly push?: boolean | undefined;
}) {
  const access = useAutomationAccess();
  const flow = useLogicFlow();
  if (!ignoreAccess && !canOpenLogicFlowTarget(target, access)) return null;
  if (!flow.available) return null;
  const open = push ? flow.pushLogicFlow : flow.openLogicFlow;
  const resolvedTitle =
    title ?? (target.title ? `View logic flow: ${target.title}` : 'View logic flow');
  if (push) {
    return (
      <Btn
        type="button"
        size={size}
        variant={variant}
        aria-label={label}
        title={resolvedTitle}
        className={className}
        icon={icon ?? <GitForkIcon className="size-3" aria-hidden="true" />}
        onClick={(event) => {
          event.stopPropagation();
          open(target);
        }}
      >
        {children}
      </Btn>
    );
  }
  const to = logicFlowFallbackPath(target);
  return (
    <Button
      asChild
      size={size}
      variant={variant}
      className={cn(
        'shared-btn',
        `shared-btn--${variant ?? 'ghost'}`,
        `shared-btn--${size ?? 'xs'}`,
        className,
      )}
    >
      <Link
        to={to}
        aria-label={label}
        title={resolvedTitle}
        onClick={(event) => {
          event.stopPropagation();
          if (!isPlainDialogClick(event)) return;
          event.preventDefault();
          open(target);
        }}
      >
        <span className="shared-btn__icon">
          {icon ?? <GitForkIcon className="size-3" aria-hidden="true" />}
        </span>
        {children}
      </Link>
    </Button>
  );
}

/**
 * Compact inline clickable rule/policy chip for simulators, POS warnings,
 * policy notes, and record fact rows. Renders nothing if the viewer cannot
 * view business rules (or workflows for `kind: 'workflow'`).
 */
export function LogicFlowInlineLink({
  target,
  label,
  children,
  className,
  push = false,
}: {
  readonly target: LogicFlowTarget;
  readonly label?: string | undefined;
  readonly children: ReactNode;
  readonly className?: string | undefined;
  readonly push?: boolean | undefined;
}) {
  const access = useAutomationAccess();
  const flow = useLogicFlow();
  if (!canOpenLogicFlowTarget(target, access)) return null;
  const open = push ? flow.pushLogicFlow : flow.openLogicFlow;
  const to = logicFlowFallbackPath(target);
  const classes = cn(
    chromeText.xs,
    focusRing,
    'inline-flex items-center gap-1 rounded-sm font-medium text-[var(--eh-ink)] underline-offset-2 hover:underline',
    className,
  );
  return (
    <Link
      to={to}
      aria-label={label}
      className={classes}
      onClick={(event) => {
        event.stopPropagation();
        if (!flow.available || !isPlainDialogClick(event)) return;
        event.preventDefault();
        open(target);
      }}
    >
      <GitForkIcon className="size-3 shrink-0" aria-hidden="true" />
      <span>{children}</span>
    </Link>
  );
}

import { useCallback, useContext, useLayoutEffect, useMemo, useRef, type ReactNode } from 'react';
import { ToastContext, type ToastApi, type ToastTone } from '@linearbits/shared/ui/toast';
import { ruleRefusalIn } from '@erp-platform/api/ruleRefusal';
import { RuleRefusalContext, type RefusalLink } from '@erp/hooks/ruleRefusalContext';
import { useAutomationAccess } from './automationAccess';
import { ruleStudioPath } from './automationPaths';
import { useLogicFlow } from './logicFlowContext';

const TROUBLE: ReadonlySet<ToastTone> = new Set(['error', 'bad', 'warn']);

/**
 * Leads every message of the ERP that shows a rule's refusal to that rule, for
 * a person who may see rules: opening the interactive Logic Flow canvas dialog
 * right over the page so what was typed stays (falling back to a new tab when
 * rendered outside `LogicFlowHost`).
 */
export function RuleRefusals({ children }: { readonly children: ReactNode }) {
  const { rules } = useAutomationAccess();
  const flow = useLogicFlow();
  const find = useCallback(
    (message: string): RefusalLink | null => {
      const rule = ruleRefusalIn(message);
      if (!rule) return null;
      return {
        ...rule,
        to: ruleStudioPath(rule.key),
        ...(flow.available
          ? {
              open: () =>
                flow.openLogicFlow({
                  kind: 'rule',
                  id: rule.key,
                  title: rule.title,
                }),
            }
          : {}),
      };
    },
    [flow],
  );
  const activeFind = rules ? find : null;
  const host = useContext(ToastContext);
  const current = useRef(activeFind);
  useLayoutEffect(() => {
    current.current = activeFind;
  });
  const toasts = useMemo<ToastApi | null>(
    () =>
      host && {
        push: (message, tone, action) => {
          const rule = !action && tone && TROUBLE.has(tone) ? current.current?.(message) : null;
          host.push(
            message,
            tone,
            rule
              ? {
                  label: 'See the rule',
                  onClick: () => {
                    if (rule.open) rule.open();
                    else window.open(rule.to, '_blank', 'noopener');
                  },
                }
              : action,
          );
        },
      },
    [host],
  );
  return (
    <RuleRefusalContext.Provider value={activeFind}>
      <ToastContext.Provider value={toasts}>{children}</ToastContext.Provider>
    </RuleRefusalContext.Provider>
  );
}

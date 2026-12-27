import { useContext, useLayoutEffect, useMemo, useRef, type ReactNode } from 'react';
import { ToastContext, type ToastApi, type ToastTone } from '@linearbits/shared/ui/toast';
import { ruleRefusalIn } from '@erp-platform/api/ruleRefusal';
import { RuleRefusalContext, type RefusalLink } from '@erp/hooks/ruleRefusalContext';
import { useAutomationAccess } from './automationAccess';
import { ruleStudioPath } from './automationPaths';

const TROUBLE: ReadonlySet<ToastTone> = new Set(['error', 'bad', 'warn']);

function refusalLink(message: string): RefusalLink | null {
  const rule = ruleRefusalIn(message);
  return rule && { ...rule, to: ruleStudioPath(rule.key) };
}

/**
 * Leads every message of the ERP that shows a rule's refusal to that rule, for
 * a person who may see rules: an error toast gets the button here, a form's
 * error (`ErpFormError`) and the undo bar a link. The rule opens beside the page,
 * so what was typed stays.
 */
export function RuleRefusals({ children }: { readonly children: ReactNode }) {
  const { rules } = useAutomationAccess();
  const find = rules ? refusalLink : null;
  const host = useContext(ToastContext);
  const current = useRef(find);
  useLayoutEffect(() => {
    current.current = find;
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
                  onClick: () => window.open(rule.to, '_blank', 'noopener'),
                }
              : action,
          );
        },
      },
    [host],
  );
  return (
    <RuleRefusalContext.Provider value={find}>
      <ToastContext.Provider value={toasts}>{children}</ToastContext.Provider>
    </RuleRefusalContext.Provider>
  );
}

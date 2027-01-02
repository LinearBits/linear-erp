import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useAutomationAccess } from '@erp/components/automationAccess';
import {
  approvalChainPath,
  ruleStudioPath,
  workflowDesignerPath,
} from '@erp/components/automationIndex';
import { ruleName } from '@erp/components/automationWords';
import { LogicFlowLink } from '@erp/components/LogicFlowButton';
import type { LogicFlowTarget } from '@erp/components/logicFlowContext';
import { Link } from 'react-router-dom';
import type { RequestSource } from '../lib/requestSource';

const KINDS = {
  chain: { words: 'the approval chain', path: approvalChainPath },
  rule: { words: 'the rule', path: (key: string) => ruleStudioPath(key) },
  workflow: { words: 'the workflow', path: workflowDesignerPath },
} as const;

/** Which chain, rule or workflow asks for a request's approval, for whoever may open it. */
export function RequestSourceNote({ source }: { readonly source: RequestSource }) {
  const access = useAutomationAccess();
  const mayOpen = { chain: access.chains, rule: access.rules, workflow: access.workflows };
  if (!mayOpen[source.kind]) return null;
  const { words, path } = KINDS[source.kind];
  const label = source.name || ruleName(source.id);
  const linkClass = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');
  const flowTarget: LogicFlowTarget | null =
    source.kind === 'rule'
      ? { kind: 'rule', id: source.id, title: label }
      : source.kind === 'workflow'
        ? { kind: 'workflow', id: source.id, title: label }
        : null;
  return (
    <p data-print="hide" className={cn(chromeText.xs, 'text-ink3')}>
      {`Asked for by ${words} `}
      {flowTarget ? (
        <LogicFlowLink target={flowTarget} fallbackTo={path(source.id)} className={linkClass}>
          {label}
        </LogicFlowLink>
      ) : (
        <Link to={path(source.id)} className={linkClass}>
          {label}
        </Link>
      )}
    </p>
  );
}

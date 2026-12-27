import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useAutomationAccess } from '@erp/components/automationAccess';
import {
  approvalChainPath,
  ruleStudioPath,
  workflowDesignerPath,
} from '@erp/components/automationIndex';
import { ruleName } from '@erp/components/automationWords';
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
  return (
    <p data-print="hide" className={cn(chromeText.xs, 'text-ink3')}>
      {`Asked for by ${words} `}
      <Link
        to={path(source.id)}
        className={cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline')}
      >
        {source.name || ruleName(source.id)}
      </Link>
    </p>
  );
}

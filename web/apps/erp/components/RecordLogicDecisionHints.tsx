import { Link } from 'react-router-dom';
import { SparklesIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpCan } from '@erp/hooks/useErpSession';
import { recordDecisions, ruleStudioPath } from './automationIndex';
import { outcomeWords, ruleName, versionWords } from './automationWords';

/**
 * The rules that decided a record, as the record itself stores them
 * (`raw_payload.logic_applied`): each with what it answered, and a link to the
 * rule. Reads nothing; draws nothing when no rule decided, or for a person who
 * may not see rules.
 */
export function RecordLogicDecisionHints({
  record,
  entity,
  className,
}: {
  readonly record: object | null | undefined;
  /** The record's type, to name a rule of the company's own by where it stands. */
  readonly entity?: string | undefined;
  readonly className?: string | undefined;
}) {
  const can = useErpCan();
  const decisions = record ? recordDecisions(record) : [];
  if (decisions.length === 0 || !can('workflowlogic:view')) return null;

  return (
    <div
      role="group"
      aria-label="Decided by rules"
      className={cn('flex flex-wrap items-center gap-1.5', className)}
    >
      <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 font-medium text-ink3')}>
        <SparklesIcon aria-hidden="true" className="size-3 text-[var(--eh-ink)]" />
        <span>Decided by</span>
      </span>
      {decisions.map((decision) => (
        <Link
          key={decision.key}
          to={ruleStudioPath(decision.key)}
          title={`Decided by ${versionWords(decision.source, decision.revision)} of this rule`}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex max-w-full items-center gap-1 rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)]',
          )}
        >
          <span className="min-w-0 truncate">{ruleName(decision.key, entity)}</span>
          {decision.outcome && (
            <span className="shrink-0 font-semibold text-ink">
              · {outcomeWords(decision.outcome).label}
            </span>
          )}
          {decision.revision > 0 && (
            <span className="shrink-0 text-ink3 tabular-nums">· version {decision.revision}</span>
          )}
        </Link>
      ))}
    </div>
  );
}

import { Link } from 'react-router-dom';
import { Sparkles } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { recordDecisions, ruleStudioPath } from './automationIndex';

function humanRuleKey(key: string): string {
  return key
    .replace(/[._-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

/**
 * Inline business-rule provenance pills rendered directly on record detail
 * headers when `raw_payload.logic_applied` contains decisions (ported from
 * archived linear-erp `RecordLogicDecisionHints`). Renders nothing when no
 * rule decided the record.
 */
export function RecordLogicDecisionHints({
  record,
  className,
}: {
  readonly record: ErpRecord | null | undefined;
  readonly className?: string | undefined;
}) {
  const decisions = record ? recordDecisions(record) : [];
  if (decisions.length === 0) return null;

  return (
    <div
      role="region"
      aria-label="Business rule decisions"
      className={cn('mb-2.5 flex flex-wrap items-center gap-1.5', className)}
    >
      <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 font-medium text-ink3')}>
        <Sparkles aria-hidden="true" className="size-3 text-[var(--eh-ink)]" />
        <span>Decided by</span>
      </span>
      {decisions.map((decision, index) => (
        <Link
          key={`${decision.key}-${decision.revision}-${index}`}
          to={ruleStudioPath(decision.key)}
          title={
            decision.revision > 0
              ? `Rule ${decision.key} (rev ${decision.revision})`
              : `Rule ${decision.key}`
          }
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex items-center gap-1 rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)]',
          )}
        >
          <span>{humanRuleKey(decision.key)}</span>
          {decision.outcome && (
            <span className="font-semibold text-ink">· {decision.outcome}</span>
          )}
          {decision.revision > 0 && (
            <span className="text-ink3 tabular-nums">r{decision.revision}</span>
          )}
        </Link>
      ))}
    </div>
  );
}

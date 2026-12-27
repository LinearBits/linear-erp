import { ChevronRightIcon } from 'lucide-react';
import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ruleStudioPath } from '@erp/components/automationIndex';
import type { LogicRule } from '../lib/logicCatalog';
import { ruleWhen, standingChips } from '../lib/ruleStanding';

/** One rule in the list: when it is asked, what it is for, and whether and whose version decides. */
export function RuleRow({
  rule,
  asked,
  waiting,
}: {
  readonly rule: LogicRule;
  /** False when the company switched the rule off. */
  readonly asked: boolean;
  /** A change of it waits for approval. */
  readonly waiting: boolean;
}) {
  const when = ruleWhen(rule);
  return (
    <li className="group relative flex flex-wrap items-center gap-x-4 gap-y-1.5 px-3 py-2.5 transition-colors focus-within:bg-panel2/50 hover:bg-panel2/50 motion-reduce:transition-none">
      <div className="min-w-0 flex-1 basis-64">
        <Link
          to={ruleStudioPath(rule.key)}
          className={cn(
            chromeText.sm,
            focusRing,
            'font-medium wrap-anywhere text-ink after:absolute after:inset-0',
          )}
        >
          {rule.title}
        </Link>
        {when && <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink2')}>{when}</p>}
        {rule.description && rule.description !== when && (
          <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>{rule.description}</p>
        )}
      </div>
      <span className="flex flex-wrap items-center gap-1.5">
        {standingChips(rule, { asked, waiting }).map((chip) => (
          <Chip key={chip.label} tone={chip.tone} icon={null}>
            {chip.label}
          </Chip>
        ))}
      </span>
      <ChevronRightIcon
        aria-hidden="true"
        className="size-3.5 shrink-0 text-ink3 max-sm:hidden rtl:-scale-x-100"
      />
    </li>
  );
}

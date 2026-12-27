import { AlertTriangleIcon, CheckCircle2Icon, XCircleIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { RuleProblem } from '../decision-table/ruleProblems';
import { LogicProblems } from './LogicProblems';

/** What the server's check of the saved rule found, and what that means for publishing it. */
export function ValidationDiagnostics({
  problems,
  onGo,
  onDismiss,
}: {
  readonly problems: readonly RuleProblem[];
  readonly onGo: (problem: RuleProblem) => void;
  readonly onDismiss: () => void;
}) {
  const stopped = problems.some((problem) => problem.severity === 'error');
  const {
    tone,
    icon: Icon,
    title,
  } = stopped
    ? {
        tone: 'border-bad/40 bg-badbg/35',
        icon: XCircleIcon,
        title: 'This rule cannot be published yet',
      }
    : problems.length > 0
      ? {
          tone: 'border-warn/40 bg-warnbg/35',
          icon: AlertTriangleIcon,
          title: 'This rule can be published. Have a look at this first:',
        }
      : {
          tone: 'border-good/40 bg-goodbg/35',
          icon: CheckCircle2Icon,
          title: 'This rule can be published',
        };
  return (
    <section
      role="status"
      aria-label="What the check found"
      className={cn('space-y-2 rounded-[var(--radius)] border p-3', tone)}
    >
      <div className="flex items-start justify-between gap-2">
        <p className={cn(chromeText.sm, 'm-0 flex items-center gap-2 font-semibold text-ink')}>
          <Icon
            aria-hidden="true"
            className={cn(
              'size-4 shrink-0',
              stopped ? 'text-bad' : problems.length > 0 ? 'text-warn' : 'text-good',
            )}
          />
          {title}
        </p>
        <Btn
          size="xs"
          variant="quiet"
          aria-label="Close what the check found"
          icon={<XIcon aria-hidden="true" className="size-3.5" />}
          onClick={onDismiss}
        />
      </div>
      {problems.length > 0 && (
        <LogicProblems problems={problems} label="What to put right" onGo={onGo} />
      )}
    </section>
  );
}

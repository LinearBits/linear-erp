import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertTriangleIcon,
  CheckCircle2Icon,
  CircleDashedIcon,
  XCircleIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import type { CheckState, CloseCheck } from '../lib/periodClose';

export const CHECK_STATES: Readonly<
  Record<CheckState, { icon: LucideIcon; className: string; label: string }>
> = {
  ok: { icon: CheckCircle2Icon, className: 'text-good', label: 'Done' },
  warn: { icon: AlertTriangleIcon, className: 'text-warn', label: 'Needs attention' },
  bad: { icon: XCircleIcon, className: 'text-bad', label: 'Problem' },
  unknown: { icon: CircleDashedIcon, className: 'text-ink3', label: 'Review' },
};

/**
 * The period close checks, each with its state, what it found, and a link to
 * where it is fixed. `extra` adds a control to a check's row (a retry).
 */
export function CloseChecklist({
  checks,
  extra,
}: {
  readonly checks: readonly CloseCheck[];
  readonly extra?: ((check: CloseCheck) => ReactNode) | undefined;
}) {
  return (
    <ol className="m-0 flex list-none flex-col p-0">
      {checks.map((check) => {
        const meta = CHECK_STATES[check.state];
        const Icon = meta.icon;
        const verb = check.state === 'ok' ? 'View' : 'Review';
        return (
          <li
            key={check.key}
            className="flex items-start gap-2.5 border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 last:border-0"
          >
            <Icon aria-hidden="true" className={cn('mt-0.5 size-4 shrink-0', meta.className)} />
            <div className="min-w-0 flex-1">
              <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
                {check.title}
                <span className="sr-only">: {meta.label}</span>
                {check.count !== undefined && (
                  <span
                    className={cn(
                      chromeText.xs,
                      'ms-1.5 rounded-full bg-panel2 px-1.5 font-normal tabular-nums text-ink2',
                    )}
                  >
                    {formatCount(check.count)}
                  </span>
                )}
              </p>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{check.detail}</p>
            </div>
            {extra?.(check)}
            {check.to && (
              <Link
                to={check.to}
                aria-label={`${verb} ${check.title}`}
                className={cn(
                  focusRing,
                  chromeText.xs,
                  'shrink-0 rounded font-medium text-[var(--eh-ink)] hover:underline',
                )}
              >
                {verb}
              </Link>
            )}
          </li>
        );
      })}
    </ol>
  );
}

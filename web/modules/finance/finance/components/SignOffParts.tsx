import type { ReactNode } from 'react';
import { CheckCircle2Icon, CircleDashedIcon, TriangleAlertIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { ErpSection } from '@erp/components/PageKit';
import type { BankLedgerLine } from '../lib/bankStatement';

export interface SignOffStep {
  readonly key: string;
  readonly title: string;
  readonly detail: ReactNode;
  /** `null` while something it needs has not been entered. */
  readonly done: boolean | null;
}

const STATES = {
  done: { icon: CheckCircle2Icon, className: 'text-good', label: 'Done' },
  open: { icon: TriangleAlertIcon, className: 'text-warn', label: 'Not yet' },
  waiting: { icon: CircleDashedIcon, className: 'text-ink3', label: 'Waiting' },
} as const;

/** What has to agree before a statement can be signed off, and what is still missing. */
export function SignOffSteps({ steps }: { readonly steps: readonly SignOffStep[] }) {
  return (
    <ol className="m-0 flex list-none flex-col p-0">
      {steps.map((step) => {
        const state = STATES[step.done === null ? 'waiting' : step.done ? 'done' : 'open'];
        const Icon = state.icon;
        return (
          <li
            key={step.key}
            className="flex items-start gap-2.5 border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 last:border-0"
          >
            <Icon aria-hidden="true" className={cn('mt-0.5 size-4 shrink-0', state.className)} />
            <div className="min-w-0 flex-1">
              <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
                {step.title}
                <span className="sr-only">: {state.label}</span>
              </p>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{step.detail}</p>
            </div>
          </li>
        );
      })}
    </ol>
  );
}

/** The sums of a sign-off, one amount per line; a `total` line is set apart. */
export function SignOffSums({
  rows,
}: {
  readonly rows: readonly {
    readonly label: string;
    readonly value: string;
    readonly total?: boolean;
    readonly warn?: boolean;
  }[];
}) {
  return (
    <dl
      className={cn(
        chromeText.sm,
        'm-0 grid grid-cols-[1fr_auto] gap-x-4 px-[var(--erp-panel-pad,0.75rem)] py-2',
      )}
    >
      {rows.map((row) => (
        <div
          key={row.label}
          className={cn(
            'col-span-2 grid grid-cols-subgrid py-0.5',
            row.total && 'border-t border-edge',
          )}
        >
          <dt className={row.total ? 'font-medium text-ink' : 'text-ink3'}>{row.label}</dt>
          <dd
            className={cn(
              'erp-num m-0 text-end',
              row.total && 'font-semibold',
              row.warn ? 'text-warn' : 'text-ink',
            )}
          >
            {row.value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** Ledger lines from before an account's first sign-off, to tick the ones the bank had not shown. */
export function EarlierLines({
  lines,
  ticked,
  startDay,
  money,
  onToggle,
}: {
  readonly lines: readonly BankLedgerLine[];
  readonly ticked: ReadonlySet<string>;
  readonly startDay: string;
  readonly money: (value: number) => string;
  readonly onToggle: (ledgerId: string) => void;
}) {
  return (
    <ErpSection title="Older lines the bank had not shown yet" count={ticked.size} padded landmark>
      <p className={cn(chromeText.xs, 'm-0 mb-2 text-ink3')}>
        Tick what was in the books before {dayMediumLabel(startDay)} but not in the opening balance:
        a cheque nobody had paid in yet, for example. Everything else counts as part of the opening
        balance.
      </p>
      <ul className="m-0 max-h-72 list-none overflow-y-auto rounded-[var(--radius)] border border-edge p-0">
        {lines.map((l) => (
          <li key={l.ledger_id} className="border-b border-edge last:border-0">
            <label className="flex cursor-pointer items-start gap-2 px-2.5 py-1.5 hover:bg-panel2">
              <input
                type="checkbox"
                className="erp-check mt-0.5 shrink-0 accent-[var(--eh)]"
                checked={ticked.has(l.ledger_id)}
                onChange={() => onToggle(l.ledger_id)}
              />
              <span className={cn(chromeText.sm, 'min-w-0 flex-1')}>
                <span className="block truncate text-ink">{l.description || l.journal_number}</span>
                <span className={cn(chromeText.tight, 'block truncate text-ink3')}>
                  {[dayMediumLabel(l.date.slice(0, 10)), l.journal_number, l.reference]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              <span className={cn(chromeText.sm, 'erp-num shrink-0 text-ink')}>
                {money(l.amount)}
              </span>
            </label>
          </li>
        ))}
      </ul>
    </ErpSection>
  );
}

import { CircleAlertIcon, CircleCheckIcon, InfoIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import type { OpeningCheck as Check, OpeningControl, OpeningProblem } from '../lib/openingBalances';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const SECTION_LABEL: Readonly<Record<OpeningProblem['section'], string>> = {
  date: 'Cutover date',
  lines: 'Trial balance',
  documents: 'Unpaid documents',
  totals: 'Totals',
};

/**
 * What the saved draft would do to the books: its two sides, how receivables
 * and payables agree with the documents behind them, and what is in the way.
 */
export function OpeningCheckSection({
  check,
  general,
  rowProblems,
  stale,
  money,
}: {
  readonly check: Check;
  /** The problems that are of no single row. */
  readonly general: readonly OpeningProblem[];
  readonly rowProblems: number;
  /** The draft was edited since it was checked. */
  readonly stale: boolean;
  readonly money: (value: number) => string;
}) {
  const control = (label: string, value: OpeningControl) => (
    <tr className={cn(chromeText.sm, 'border-b border-edge last:border-0')}>
      <th scope="row" className={cn(CELL, 'text-start font-normal text-ink')}>
        {label}
      </th>
      <td className={cn(CELL, 'erp-num')}>
        {value.entered === null ? (
          <span className="text-ink3">From the documents</span>
        ) : (
          money(value.entered)
        )}
      </td>
      <td className={cn(CELL, 'erp-num')}>{money(value.documents)}</td>
      <td className={cn(CELL, 'erp-num', value.difference !== 0 && 'font-medium text-bad')}>
        {money(value.difference)}
      </td>
    </tr>
  );
  const problems = general.length + rowProblems;
  return (
    <ErpSection
      title="Check"
      landmark
      actions={
        stale ? (
          <Chip tone="muted">Save to check again</Chip>
        ) : (
          <Chip tone={problems > 0 ? 'bad' : check.difference !== 0 ? 'warn' : 'good'}>
            {problems > 0
              ? `${problems} to correct`
              : check.difference !== 0
                ? `Out by ${money(Math.abs(check.difference))}`
                : 'Ready to post'}
          </Chip>
        )
      }
    >
      <ul className={cn(chromeText.sm, 'm-0 flex list-none flex-col gap-1.5 px-3 py-2')}>
        {general.map((p) => (
          <li key={`${p.section}-${p.message}`} className="flex items-start gap-2 text-bad">
            <CircleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
            <span>
              <span className="font-medium">{SECTION_LABEL[p.section]}.</span> {p.message}
            </span>
          </li>
        ))}
        {rowProblems > 0 && (
          <li className="flex items-start gap-2 text-bad">
            <CircleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
            <span>
              {rowProblems === 1
                ? 'One row needs correcting. It is marked in its table.'
                : `${rowProblems} rows need correcting. They are marked in their tables.`}
            </span>
          </li>
        )}
        {problems === 0 && (
          <li
            className={cn(
              'flex items-start gap-2',
              check.difference === 0 ? 'text-ink' : 'text-warn',
            )}
          >
            {check.difference === 0 ? (
              <CircleCheckIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-good" />
            ) : (
              <CircleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
            )}
            <span>
              {check.difference === 0
                ? `Debits and credits are both ${money(check.debit)}.`
                : `Debits are ${money(check.debit)} and credits ${money(check.credit)}. If you post it like this, the difference of ${money(Math.abs(check.difference))} stays on opening balance equity for you to clear.`}
            </span>
          </li>
        )}
        {check.notes.map((note) => (
          <li key={note} className="flex items-start gap-2 text-ink2">
            <InfoIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-ink3" />
            <span>{note}</span>
          </li>
        ))}
      </ul>
      <div className="overflow-x-auto border-t border-edge">
        <table aria-label="Receivables and payables" className="w-full min-w-[32rem]">
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={HEAD_CELL}>
                <span className="sr-only">Account</span>
              </th>
              <th scope="col" className={NUM_HEAD}>
                Trial balance
              </th>
              <th scope="col" className={NUM_HEAD}>
                Unpaid documents
              </th>
              <th scope="col" className={NUM_HEAD}>
                Difference
              </th>
            </tr>
          </thead>
          <tbody>
            {control('Accounts receivable', check.receivable)}
            {control('Accounts payable', check.payable)}
          </tbody>
        </table>
      </div>
    </ErpSection>
  );
}

import { useId, useMemo } from 'react';
import { PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { groupAccountRefs, type AccountRef } from '../lib/journalDraft';
import { emptyOpeningLine, lineTotals, type LineDraft } from '../lib/openingBalances';
import {
  CsvUpload,
  OpeningPager,
  RemoveRowButton,
  RowProblem,
  useOpeningRows,
} from './OpeningRows';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const TYPE_GROUPS: Readonly<Record<string, string>> = {
  asset: 'Assets',
  liability: 'Liabilities',
  equity: 'Equity',
  revenue: 'Revenue',
  expense: 'Expenses',
};

/**
 * The old trial balance: an account and the debit or credit it had at the end
 * of the cutover date. A row read from a file keeps the name the old books
 * gave the account until one of this company's accounts is chosen for it.
 */
export function OpeningLinesSection({
  lines,
  accounts,
  inactive,
  problems,
  decimals,
  money,
  busy,
  onChange,
  onCsv,
}: {
  readonly lines: readonly LineDraft[];
  readonly accounts: readonly AccountRef[];
  readonly inactive: ReadonlySet<string>;
  readonly problems: ReadonlyMap<string, string>;
  readonly decimals: number;
  readonly money: (value: number) => string;
  readonly busy: boolean;
  readonly onChange: (lines: readonly LineDraft[], edited?: string) => void;
  readonly onCsv: (text: string, fileName: string) => void;
}) {
  const ids = useId();
  const groups = useMemo(() => groupAccountRefs(accounts, inactive), [accounts, inactive]);
  const byId = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const view = useOpeningRows(lines, problems);
  const totals = lineTotals(lines, decimals);
  const patch = (key: string, change: Partial<LineDraft>) =>
    onChange(
      lines.map((l) => (l.key === key ? { ...l, ...change } : l)),
      key,
    );

  return (
    <ErpSection
      title="Trial balance"
      count={lines.length}
      landmark
      actions={
        <>
          <ReportCsvButton
            title="Trial balance template"
            fileName="opening-trial-balance.csv"
            label="Template"
            header={['Account code', 'Account name', 'Debit', 'Credit']}
            rows={() =>
              accounts.filter((a) => !inactive.has(a.id)).map((a) => [a.code, a.name, '', ''])
            }
          />
          <CsvUpload label="Read the trial balance from a CSV" disabled={busy} onText={onCsv} />
        </>
      }
    >
      <p className={cn(chromeText.sm, 'm-0 border-b border-edge px-3 py-2 text-ink2')}>
        The balance of every account at the end of that day, as your old books show it. You may
        leave out receivables and payables: they come from the invoices and bills below.
      </p>
      <div className="overflow-x-auto">
        <table aria-label="Trial balance lines" className="w-full min-w-[40rem]">
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={HEAD_CELL}>
                Account
              </th>
              <th scope="col" className={cn(NUM_HEAD, 'w-40')}>
                Debit
              </th>
              <th scope="col" className={cn(NUM_HEAD, 'w-40')}>
                Credit
              </th>
              <th scope="col" className={cn(HEAD_CELL, 'w-10')}>
                <span className="sr-only">Remove</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {view.visible.map((line, i) => {
              const name = `Line ${view.first + i + 1}`;
              const problem = problems.get(line.key);
              const problemId = `${ids}-${line.key}`;
              const described = problem
                ? { 'aria-describedby': problemId, 'aria-invalid': true as const }
                : {};
              const chosen = byId.get(line.account_id);
              const amount = (field: 'debit' | 'credit') => (
                <TextInput
                  aria-label={`${name} ${field}`}
                  {...described}
                  inputMode="decimal"
                  autoComplete="off"
                  className="text-end tabular-nums"
                  value={line[field]}
                  onChange={(e) =>
                    patch(line.key, {
                      [field]: e.target.value,
                      ...(e.target.value.trim()
                        ? { [field === 'debit' ? 'credit' : 'debit']: '' }
                        : {}),
                    })
                  }
                />
              );
              return (
                <tr key={line.key} className="border-b border-edge align-top last:border-0">
                  <td className={CELL}>
                    <select
                      aria-label={`${name} account`}
                      {...described}
                      className={cn(INPUT_CLS, 'erp-select')}
                      value={line.account_id}
                      onChange={(e) => patch(line.key, { account_id: e.target.value })}
                    >
                      <option value="">
                        {line.label ? `Choose an account for ${line.label}…` : 'Choose an account…'}
                      </option>
                      {groups.map(([type, list]) => (
                        <optgroup key={type} label={TYPE_GROUPS[type] ?? 'Other'}>
                          {list.map((a) => (
                            <option key={a.id} value={a.id}>
                              {a.code} {a.name}
                            </option>
                          ))}
                        </optgroup>
                      ))}
                      {line.account_id && (!chosen || inactive.has(line.account_id)) && (
                        <option value={line.account_id}>
                          {chosen ? `${chosen.code} ${chosen.name} (inactive)` : 'Unknown account'}
                        </option>
                      )}
                    </select>
                    {problem && <RowProblem id={problemId}>{problem}</RowProblem>}
                    {!problem && line.account_id && line.label && (
                      <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink3')}>
                        {line.label} in the file
                      </p>
                    )}
                  </td>
                  <td className={CELL}>{amount('debit')}</td>
                  <td className={CELL}>{amount('credit')}</td>
                  <td className={CELL}>
                    <RemoveRowButton
                      label={`Remove ${name.toLowerCase()}`}
                      onClick={() => onChange(lines.filter((l) => l.key !== line.key))}
                    />
                  </td>
                </tr>
              );
            })}
          </tbody>
          <tfoot>
            <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2')}>
              <td className={CELL}>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<PlusIcon className="size-3" />}
                  onClick={() => {
                    onChange([...lines, emptyOpeningLine()]);
                    view.showLast();
                  }}
                >
                  Add an account
                </Btn>
              </td>
              <td className={cn(CELL, 'erp-num font-semibold text-ink')}>{money(totals.debit)}</td>
              <td className={cn(CELL, 'erp-num font-semibold text-ink')}>{money(totals.credit)}</td>
              <td />
            </tr>
          </tfoot>
        </table>
      </div>
      <OpeningPager view={view} noun="lines" />
    </ErpSection>
  );
}

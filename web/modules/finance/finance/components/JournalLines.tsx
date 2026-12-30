import { useId } from 'react';
import { Link } from 'react-router-dom';
import { CheckCircle2Icon, CopyIcon, EqualIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatDate } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import {
  balancingLine,
  type AccountRef,
  type JournalLineDraft,
  type JournalTotals,
  type JournalViewRow,
} from '../lib/journalDraft';
import type { CostCenterRef } from '../lib/costCenterOptions';
import { accountLedgerPath } from '../lib/links';
import { CostCenterSelect } from './CostCenterSelect';
import { CELL, HEAD_CELL, NUM_HEAD, PanelSkeleton } from './ReportParts';

const TYPE_GROUPS: Readonly<Record<string, string>> = {
  asset: 'Assets',
  liability: 'Liabilities',
  equity: 'Equity',
  revenue: 'Revenue',
  expense: 'Expenses',
};

const LINE_BUTTON = cn(
  focusRing,
  'grid size-7 place-items-center rounded text-ink3 disabled:opacity-40',
);

/**
 * The lines of a draft journal: an account, a memo, and a debit or a credit
 * per line, with a live check that debits equal credits and a button per
 * line that balances the journal on it.
 */
export function JournalLinesEditor({
  lines,
  accountGroups,
  inactive,
  accountLabel,
  costCenters,
  problems,
  totals,
  decimals,
  money,
  describedBy,
  onChange,
  onRemove,
  onDuplicate,
  onUndo,
  onBalance,
  onAdd,
}: {
  readonly lines: readonly JournalLineDraft[];
  /** Active accounts by type, in statement order. */
  readonly accountGroups: readonly (readonly [string, readonly AccountRef[]])[];
  readonly inactive: ReadonlySet<string>;
  readonly accountLabel: (id: string) => string;
  /** Empty for a company without cost centers: the lines then offer none. */
  readonly costCenters: readonly CostCenterRef[];
  /** Each line's problem, shown once the journal has been edited. */
  readonly problems: ReadonlyMap<string, string>;
  readonly totals: JournalTotals;
  readonly decimals: number;
  readonly money: (value: number) => string;
  readonly describedBy?: string | undefined;
  readonly onChange: (key: string, patch: Partial<JournalLineDraft>) => void;
  readonly onRemove: (key: string) => void;
  readonly onDuplicate: (line: JournalLineDraft) => void;
  readonly onUndo: (() => void) | undefined;
  readonly onBalance: () => void;
  readonly onAdd: () => void;
}) {
  const problemId = useId();
  const zero = (0).toFixed(decimals);
  const split = costCenters.length > 0 || lines.some((line) => line.cost_center_id);
  return (
    <ErpSection
      title="Lines"
      count={totals.lines}
      landmark
      actions={
        <Chip tone={totals.balanced ? 'good' : totals.lines === 0 ? 'muted' : 'warn'}>
          {totals.balanced
            ? 'Balanced'
            : totals.lines === 0
              ? 'No lines yet'
              : totals.difference === 0
                ? 'Check amounts'
                : `Out by ${money(Math.abs(totals.difference))}`}
        </Chip>
      }
    >
      <div className="overflow-x-auto">
        <table
          aria-label="Journal lines"
          className={cn('w-full', split ? 'min-w-[54rem]' : 'min-w-[44rem]')}
          aria-describedby={describedBy}
        >
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={HEAD_CELL}>
                Account
              </th>
              <th scope="col" className={HEAD_CELL}>
                Memo
              </th>
              {split && (
                <th scope="col" className={cn(HEAD_CELL, 'w-44')}>
                  Cost center
                </th>
              )}
              <th scope="col" className={cn(NUM_HEAD, 'w-32')}>
                Debit
              </th>
              <th scope="col" className={cn(NUM_HEAD, 'w-32')}>
                Credit
              </th>
              <th scope="col" className={cn(HEAD_CELL, 'w-16')}>
                <span className="sr-only">Line actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {lines.map((line, index) => {
              const problem = problems.get(line.key);
              const label = `Line ${index + 1}`;
              const problemFor = `${problemId}-${index}`;
              return (
                <tr key={line.key} className="border-b border-edge align-top last:border-0">
                  <td className={CELL}>
                    <select
                      aria-label={`${label} account`}
                      aria-describedby={problem ? problemFor : undefined}
                      aria-invalid={problem ? true : undefined}
                      className={cn(INPUT_CLS, 'erp-select')}
                      value={line.account_id}
                      onChange={(e) => onChange(line.key, { account_id: e.target.value })}
                    >
                      <option value="">Choose an account…</option>
                      {accountGroups.map(([type, list]) => (
                        <optgroup key={type} label={TYPE_GROUPS[type] ?? 'Other'}>
                          {list.map((a) => (
                            <option key={a.id} value={a.id}>
                              {a.code} {a.name}
                            </option>
                          ))}
                        </optgroup>
                      ))}
                      {line.account_id && inactive.has(line.account_id) && (
                        <option value={line.account_id}>
                          {accountLabel(line.account_id)} (inactive)
                        </option>
                      )}
                    </select>
                    {problem && (
                      <p
                        id={problemFor}
                        role="alert"
                        className={cn(chromeText.xs, 'mt-1 text-bad')}
                      >
                        {problem}
                      </p>
                    )}
                  </td>
                  <td className={CELL}>
                    <TextInput
                      aria-label={`${label} memo`}
                      value={line.description}
                      placeholder={index === 0 ? 'Rent for the shop' : undefined}
                      onChange={(e) => onChange(line.key, { description: e.target.value })}
                    />
                  </td>
                  {split && (
                    <td className={CELL}>
                      <CostCenterSelect
                        aria-label={`${label} cost center`}
                        centers={costCenters}
                        value={line.cost_center_id}
                        onChange={(id) => onChange(line.key, { cost_center_id: id })}
                      />
                    </td>
                  )}
                  <td className={CELL}>
                    <TextInput
                      aria-label={`${label} debit`}
                      aria-describedby={problem ? problemFor : undefined}
                      aria-invalid={problem ? true : undefined}
                      inputMode="decimal"
                      className="text-end tabular-nums"
                      value={line.debit}
                      placeholder={
                        line.side === 'debit' && !line.debit && !line.credit ? zero : undefined
                      }
                      onChange={(e) =>
                        onChange(line.key, {
                          debit: e.target.value,
                          ...(e.target.value.trim() ? { credit: '' } : {}),
                        })
                      }
                    />
                  </td>
                  <td className={CELL}>
                    <TextInput
                      aria-label={`${label} credit`}
                      aria-describedby={problem ? problemFor : undefined}
                      aria-invalid={problem ? true : undefined}
                      inputMode="decimal"
                      className="text-end tabular-nums"
                      value={line.credit}
                      placeholder={
                        line.side === 'credit' && !line.debit && !line.credit ? zero : undefined
                      }
                      onChange={(e) =>
                        onChange(line.key, {
                          credit: e.target.value,
                          ...(e.target.value.trim() ? { debit: '' } : {}),
                        })
                      }
                    />
                  </td>
                  <td className={CELL}>
                    <span className="flex justify-end gap-0.5">
                      <button
                        tabIndex={0}
                        type="button"
                        title="Balance the journal on this line"
                        aria-label={`Balance the journal on ${label.toLowerCase()}`}
                        disabled={totals.difference === 0}
                        onClick={() => {
                          const next = balancingLine(lines, line.key, decimals);
                          if (next) onChange(line.key, next);
                        }}
                        className={cn(LINE_BUTTON, 'hover:bg-panel2 hover:text-ink')}
                      >
                        <EqualIcon aria-hidden="true" className="size-3.5" />
                      </button>
                      <button
                        tabIndex={0}
                        type="button"
                        title="Duplicate line"
                        aria-label={`Duplicate ${label.toLowerCase()}`}
                        onClick={() => onDuplicate(line)}
                        className={cn(LINE_BUTTON, 'hover:bg-panel2 hover:text-ink')}
                      >
                        <CopyIcon aria-hidden="true" className="size-3.5" />
                      </button>
                      <button
                        tabIndex={0}
                        type="button"
                        title="Remove line"
                        aria-label={`Remove ${label.toLowerCase()}`}
                        disabled={lines.length <= 2}
                        onClick={() => onRemove(line.key)}
                        className={cn(LINE_BUTTON, 'hover:bg-badbg hover:text-bad')}
                      >
                        <Trash2Icon aria-hidden="true" className="size-3.5" />
                      </button>
                    </span>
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
                  onClick={onAdd}
                >
                  Add line
                </Btn>
                {totals.difference !== 0 && (
                  <Btn size="xs" variant="quiet" onClick={onBalance}>
                    Add balancing line
                  </Btn>
                )}
                {onUndo && (
                  <Btn size="xs" variant="quiet" onClick={onUndo}>
                    Undo removal
                  </Btn>
                )}
              </td>
              <th
                scope="row"
                colSpan={split ? 2 : 1}
                className={cn(CELL, 'text-end font-medium text-ink3')}
              >
                Totals
              </th>
              <td className={cn(CELL, 'erp-num font-semibold text-ink')}>{money(totals.debit)}</td>
              <td className={cn(CELL, 'erp-num font-semibold text-ink')}>{money(totals.credit)}</td>
              <td />
            </tr>
          </tfoot>
        </table>
      </div>
      <p
        className={cn(chromeText.xs, 'm-0 border-t border-edge px-3 py-1.5 text-ink3')}
        aria-live="polite"
      >
        {countOf(totals.lines, 'line')}
        {totals.balanced
          ? '. Debits equal credits.'
          : totals.lines > 0 && totals.difference !== 0
            ? `. Debits are ${totals.difference > 0 ? 'more' : 'less'} than credits by ${money(Math.abs(totals.difference))}.`
            : '.'}
      </p>
    </ErpSection>
  );
}

/** A journal's lines as posted, each account opening its ledger for the journal's month. */
export function JournalLinesView({
  rows,
  journalDate,
  postedAt,
  loading,
  accountLabel,
  costCenterLabel,
  money,
}: {
  readonly rows: readonly JournalViewRow[];
  /** The journal's date (`YYYY-MM-DD…`). */
  readonly journalDate: string;
  /** When it was posted; omitted for a journal that is not posted. */
  readonly postedAt?: string | undefined;
  readonly loading: boolean;
  readonly accountLabel: (id: string) => string;
  readonly costCenterLabel: (id: string) => string;
  readonly money: (value: number) => string;
}) {
  const split = rows.some((row) => row.costCenterId);
  const debit = rows.reduce((s, r) => s + r.debit, 0);
  const credit = rows.reduce((s, r) => s + r.credit, 0);
  return (
    <ErpSection title="Lines" count={loading && rows.length === 0 ? undefined : rows.length}>
      {loading && rows.length === 0 ? (
        <PanelSkeleton label="Loading the lines" lines={4} />
      ) : (
        <div className="overflow-x-auto">
          <table aria-label="Journal lines" className="w-full min-w-[36rem]">
            <thead>
              <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                <th scope="col" className={HEAD_CELL}>
                  Account
                </th>
                <th scope="col" className={HEAD_CELL}>
                  Memo
                </th>
                {split && (
                  <th scope="col" className={HEAD_CELL}>
                    Cost center
                  </th>
                )}
                <th scope="col" className={NUM_HEAD}>
                  Debit
                </th>
                <th scope="col" className={NUM_HEAD}>
                  Credit
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr
                  key={row.key}
                  className={cn(chromeText.sm, 'border-b border-edge last:border-0')}
                >
                  <td className={CELL}>
                    {row.accountId ? (
                      <Link
                        to={accountLedgerPath(
                          row.accountId,
                          journalDate.slice(0, 7) + '-01',
                          journalDate.slice(0, 10),
                        )}
                        className={cn(focusRing, 'rounded text-ink hover:underline')}
                      >
                        {accountLabel(row.accountId)}
                      </Link>
                    ) : (
                      '—'
                    )}
                  </td>
                  <td className={cn(CELL, 'text-ink2')}>{row.memo || '—'}</td>
                  {split && (
                    <td className={cn(CELL, 'text-ink2')}>
                      {costCenterLabel(row.costCenterId) || 'Unassigned'}
                    </td>
                  )}
                  <td className={cn(CELL, 'erp-num')}>{row.debit ? money(row.debit) : ''}</td>
                  <td className={cn(CELL, 'erp-num')}>{row.credit ? money(row.credit) : ''}</td>
                </tr>
              ))}
              {rows.length === 0 && (
                <tr>
                  <td colSpan={4} className={cn(CELL, chromeText.sm, 'py-4 text-center text-ink3')}>
                    This journal has no lines.
                  </td>
                </tr>
              )}
            </tbody>
            <tfoot>
              <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2 font-semibold')}>
                <th scope="row" colSpan={split ? 3 : 2} className={cn(CELL, 'text-end text-ink3')}>
                  Totals
                </th>
                <td className={cn(CELL, 'erp-num')}>{money(debit)}</td>
                <td className={cn(CELL, 'erp-num')}>{money(credit)}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
      {postedAt !== undefined && (
        <p
          className={cn(
            chromeText.xs,
            'm-0 flex items-center gap-1.5 border-t border-edge px-3 py-1.5 text-ink3',
          )}
        >
          <CheckCircle2Icon aria-hidden="true" className="size-3.5 text-good" />
          Posted {formatDate(postedAt)}. A posted journal is changed only by reversing it.
        </p>
      )}
    </ErpSection>
  );
}

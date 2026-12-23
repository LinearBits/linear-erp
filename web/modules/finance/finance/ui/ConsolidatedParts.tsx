import { useState } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import {
  MISMATCH_WORDS,
  type ConsolidatedCompany,
  type ConsolidatedStatements,
} from '../lib/consolidated';
import { formatMoney } from '@erp/kit/format';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const NUM = cn(CELL, 'erp-num');

/** The column of what the companies owe and sold each other, taken out of the sum. */
export const BETWEEN_THEM = 'Between them';

/** Which companies are added up. The last one ticked cannot be taken out. */
export function CompanyChoice({
  companies,
  chosen,
  onChange,
}: {
  readonly companies: readonly ConsolidatedCompany[];
  readonly chosen: readonly string[];
  readonly onChange: (ids: readonly string[]) => void;
}) {
  return (
    <fieldset className="m-0 flex min-w-0 flex-wrap gap-x-5 gap-y-2 border-0 p-0">
      <legend className="sr-only">Companies to add up</legend>
      {companies.map((c) => {
        const on = chosen.includes(c.id);
        return (
          <label
            key={c.id}
            className={cn(chromeText.sm, 'inline-flex min-h-8 items-center gap-2 text-ink')}
          >
            <input
              type="checkbox"
              checked={on}
              disabled={on && chosen.length === 1}
              onChange={() =>
                onChange(
                  companies
                    .filter((o) => (o.id === c.id ? !on : chosen.includes(o.id)))
                    .map((o) => o.id),
                )
              }
            />
            <span>{c.name}</span>
            <span className={cn(chromeText.xs, 'text-ink3')}>{c.currency}</span>
          </label>
        );
      })}
    </fieldset>
  );
}

/** What one unit of another currency is worth here: used once the field is left. */
export function RateField({
  company,
  currency,
  typed,
  day,
  onCommit,
}: {
  readonly company: ConsolidatedCompany;
  readonly currency: string;
  readonly typed: string;
  /** The day of the stored rate, as shown to a reader. */
  readonly day: string;
  readonly onCommit: (text: string) => void;
}) {
  const [draft, setDraft] = useState(typed);
  const stored = company.rate_day ? String(company.rate) : '';
  const commit = () => {
    if (draft.trim() !== typed) onCommit(draft.trim());
  };
  const wrong = draft.trim() !== '' && !(Number(draft) > 0);
  return (
    <Field
      label={`1 ${company.currency} in ${currency}`}
      dense
      className="w-52"
      error={wrong ? 'Enter a rate above zero.' : undefined}
      hint={
        typed ? 'Your own rate' : stored ? `Your rate from ${day}` : 'No rate yet. Enter one here.'
      }
    >
      <TextInput
        type="number"
        inputMode="decimal"
        min="0"
        step="any"
        value={draft}
        placeholder={stored}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') commit();
        }}
      />
    </Field>
  );
}

/** Every account with its balance in each company, and the debit or credit of them all. */
export function ConsolidatedTrialBalance({
  report,
  headers: names,
  eliminated,
  title,
  decimals,
  money,
}: {
  readonly report: ConsolidatedStatements;
  /** The names of the companies added up, in the order of the amounts. */
  readonly headers: readonly string[];
  /** Shows a column for what is taken out between the companies. */
  readonly eliminated: boolean;
  readonly title: string;
  readonly decimals: number;
  readonly money: (value: number) => string;
}) {
  const headers = eliminated ? [...names, BETWEEN_THEM] : names;
  const lines = report.trial_balance.map((line) =>
    eliminated ? { ...line, amounts: [...line.amounts, line.elimination] } : line,
  );
  const side = (value: number) => (value > 0 ? value : 0);
  return (
    <ErpSection
      title="Trial balance"
      description="Each company’s balance per account: a credit has a minus. Accounts with the same code and name are one line."
      count={lines.length}
      landmark
      actions={
        <ReportCsvButton
          title={title}
          header={['Code', 'Account', 'Type', ...headers, 'Debit', 'Credit']}
          rows={() => [
            ...lines.map((l) => [
              l.code,
              l.name,
              l.type,
              ...l.amounts.map((a) => a.toFixed(decimals)),
              side(l.total).toFixed(decimals),
              side(-l.total).toFixed(decimals),
            ]),
            [
              '',
              'Total',
              '',
              ...headers.map(() => ''),
              report.total_debit.toFixed(decimals),
              report.total_credit.toFixed(decimals),
            ],
          ]}
          disabled={lines.length === 0}
        />
      }
    >
      <div className="overflow-x-auto">
        <table
          aria-label="Trial balance of the companies"
          className="w-full"
          style={{ minWidth: `${30 + headers.length * 8}rem` }}
        >
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={cn(HEAD_CELL, 'sticky start-0 bg-panel')}>
                Account
              </th>
              {headers.map((header, i) => (
                <th key={`${header}-${i}`} scope="col" className={NUM_HEAD}>
                  {header}
                </th>
              ))}
              <th scope="col" className={NUM_HEAD}>
                Total debit
              </th>
              <th scope="col" className={NUM_HEAD}>
                Total credit
              </th>
            </tr>
          </thead>
          <tbody>
            {lines.map((line) => (
              <tr
                key={`${line.type}|${line.code}|${line.name}`}
                className={cn(chromeText.sm, 'border-b border-edge')}
              >
                <th
                  scope="row"
                  className={cn(CELL, 'sticky start-0 bg-panel text-start font-normal text-ink')}
                >
                  <span className={cn(chromeText.xs, 'me-1.5 font-mono text-ink3')}>
                    {line.code}
                  </span>
                  {line.name}
                </th>
                {line.amounts.map((amount, i) => (
                  <td key={i} className={cn(NUM, 'text-ink2')}>
                    {amount === 0 ? null : money(amount)}
                  </td>
                ))}
                <td className={cn(NUM, 'text-ink')}>{line.total > 0 && money(line.total)}</td>
                <td className={cn(NUM, 'text-ink')}>{line.total < 0 && money(-line.total)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2 font-semibold')}>
              <th scope="row" className={cn(CELL, 'sticky start-0 bg-panel2 text-start text-ink')}>
                Total
              </th>
              {headers.map((header, i) => (
                <td key={`${header}-${i}`} />
              ))}
              <td className={NUM}>{money(report.total_debit)}</td>
              <td className={NUM}>{money(report.total_credit)}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </ErpSection>
  );
}

/** What two companies do not say the same about. The difference is still in the statements. */
export function ConsolidatedMismatches({ report }: { readonly report: ConsolidatedStatements }) {
  const names = new Map(report.companies.map((c) => [c.id, c.name] as const));
  return (
    <ErpSection
      title="Does not match"
      description="Two companies do not say the same about these, so the difference is still in the totals."
      count={report.mismatches.length}
      landmark
    >
      <div className="overflow-x-auto">
        <table aria-label="Amounts that do not match" className="w-full min-w-[40rem]">
          <thead>
            <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
              <th scope="col" className={HEAD_CELL}>
                Company
              </th>
              <th scope="col" className={NUM_HEAD}>
                Has
              </th>
              <th scope="col" className={HEAD_CELL}>
                Other company
              </th>
              <th scope="col" className={NUM_HEAD}>
                Has
              </th>
              <th scope="col" className={NUM_HEAD}>
                Difference
              </th>
            </tr>
          </thead>
          <tbody>
            {report.mismatches.map((m) => {
              const words = MISMATCH_WORDS[m.kind];
              return (
                <tr
                  key={`${m.kind}|${m.company_id}|${m.other_company_id}|${m.currency}`}
                  className={cn(chromeText.sm, 'border-b border-edge last:border-0')}
                >
                  <th scope="row" className={cn(CELL, 'text-start font-normal text-ink')}>
                    {names.get(m.company_id)}
                    <span className={cn(chromeText.xs, 'block text-ink3')}>{words.title}</span>
                  </th>
                  <td className={NUM}>{formatMoney(m.amount, m.currency)}</td>
                  <td className={cn(CELL, 'text-ink')}>
                    {names.get(m.other_company_id)}
                    <span className={cn(chromeText.xs, 'block text-ink3')}>{words.other}</span>
                  </td>
                  <td className={NUM}>{formatMoney(m.other_amount, m.currency)}</td>
                  <td className={cn(NUM, 'font-medium text-ink')}>
                    {formatMoney(m.difference, m.currency)}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </ErpSection>
  );
}

import { useId } from 'react';
import { PlusIcon, ReceiptIcon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { ErpEmpty, ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import {
  documentTotal,
  emptyOpeningDocument,
  type DocumentDraft,
  type OpeningKind,
  type OpeningSide,
} from '../lib/openingBalances';
import {
  CsvUpload,
  OpeningPager,
  RemoveRowButton,
  RowProblem,
  useOpeningRows,
} from './OpeningRows';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const COPY = {
  receivable: {
    title: 'Unpaid customer invoices',
    party: 'Customer',
    entity: 'Customer',
    document: 'Invoice',
    intro:
      'Every invoice your customers had not paid in full by that day, with what is still open on it. A credit you owe a customer goes here too, as a credit.',
    file: 'opening-customer-invoices.csv',
    upload: 'Read unpaid customer invoices from a CSV',
    add: 'Add an invoice',
  },
  payable: {
    title: 'Unpaid supplier bills',
    party: 'Supplier',
    entity: 'Vendor',
    document: 'Bill',
    intro:
      'Every bill you had not paid in full by that day, with what is still open on it. A credit a supplier owes you goes here too, as a credit.',
    file: 'opening-supplier-bills.csv',
    upload: 'Read unpaid supplier bills from a CSV',
    add: 'Add a bill',
  },
} as const;

/**
 * The unpaid invoices or bills behind the trial balance's receivables or
 * payables. Each becomes one of this company's own once posted, and is then
 * paid, chased and credited like any other.
 */
export function OpeningDocumentsSection({
  side,
  documents,
  problems,
  base,
  decimals,
  cutoverDate,
  money,
  busy,
  onChange,
  onCsv,
}: {
  readonly side: OpeningSide;
  readonly documents: readonly DocumentDraft[];
  readonly problems: ReadonlyMap<string, string>;
  /** The company's currency. */
  readonly base: string;
  readonly decimals: number;
  readonly cutoverDate: string;
  readonly money: (value: number) => string;
  readonly busy: boolean;
  readonly onChange: (documents: readonly DocumentDraft[], edited?: string) => void;
  readonly onCsv: (text: string, fileName: string) => void;
}) {
  const ids = useId();
  const copy = COPY[side];
  const view = useOpeningRows(documents, problems);
  const { total, foreign } = documentTotal(documents, base, decimals);
  const patch = (key: string, change: Partial<DocumentDraft>) =>
    onChange(
      documents.map((d) => (d.key === key ? { ...d, ...change } : d)),
      key,
    );
  const add = () => {
    onChange([...documents, emptyOpeningDocument(side)]);
    view.showLast();
  };

  return (
    <ErpSection
      title={copy.title}
      count={documents.length}
      landmark
      actions={
        <>
          <ReportCsvButton
            title={`${copy.title} template`}
            fileName={copy.file}
            label="Template"
            header={[
              copy.party,
              'Number',
              'Date',
              'Due date',
              'Amount due',
              'Currency',
              'Exchange rate',
            ]}
            rows={() => []}
          />
          <CsvUpload label={copy.upload} disabled={busy} onText={onCsv} />
        </>
      }
    >
      <p className={cn(chromeText.sm, 'm-0 border-b border-edge px-3 py-2 text-ink2')}>
        {copy.intro}
      </p>
      {documents.length === 0 ? (
        <ErpEmpty
          className="py-3"
          title={`No unpaid ${side === 'receivable' ? 'invoices' : 'bills'} yet`}
          icon={<ReceiptIcon />}
          hint="Add them one by one, or read them from a CSV."
          action={
            <Btn size="sm" variant="ghost" icon={<PlusIcon className="size-3.5" />} onClick={add}>
              {copy.add}
            </Btn>
          }
        />
      ) : (
        <div className="overflow-x-auto">
          <table aria-label={copy.title} className="w-full min-w-[62rem]">
            <thead>
              <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                <th scope="col" className={HEAD_CELL}>
                  {copy.party}
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-28')}>
                  Type
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-36')}>
                  Number
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-36')}>
                  Date
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-36')}>
                  Due
                </th>
                <th scope="col" className={cn(NUM_HEAD, 'w-32')}>
                  Still open
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-20')}>
                  Currency
                </th>
                <th scope="col" className={cn(NUM_HEAD, 'w-24')}>
                  Rate
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-10')}>
                  <span className="sr-only">Remove</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {view.visible.map((doc, i) => {
                const name = `${copy.document} ${view.first + i + 1}`;
                const problem = problems.get(doc.key);
                const problemId = `${ids}-${doc.key}`;
                const described = problem
                  ? { 'aria-describedby': problemId, 'aria-invalid': true as const }
                  : {};
                const normalizedBase = base.trim().toUpperCase();
                const normalizedCurrency = doc.currency.trim().toUpperCase();
                const foreignRow =
                  Boolean(normalizedCurrency) && normalizedCurrency !== normalizedBase;
                return (
                  <tr key={doc.key} className="border-b border-edge align-top last:border-0">
                    <td className={CELL}>
                      {doc.party_id && doc.party_name ? (
                        <span className={cn(chromeText.sm, 'flex min-h-8 items-center gap-2')}>
                          <span className="min-w-0 truncate text-ink">{doc.party_name}</span>
                          <Btn
                            size="xs"
                            variant="quiet"
                            aria-label={`Change the ${copy.party.toLowerCase()} of ${name.toLowerCase()}`}
                            onClick={() => patch(doc.key, { party_id: '', party_name: '' })}
                          >
                            Change
                          </Btn>
                        </span>
                      ) : (
                        <RefPicker
                          entity={copy.entity}
                          name={`${doc.key}-party`}
                          label={`${name} ${copy.party.toLowerCase()}`}
                          value={doc.party_id}
                          placeholder={doc.label || undefined}
                          onChange={(id) => patch(doc.key, { party_id: id, party_name: '' })}
                          {...described}
                        />
                      )}
                      {problem && <RowProblem id={problemId}>{problem}</RowProblem>}
                    </td>
                    <td className={CELL}>
                      <select
                        aria-label={`${name} type`}
                        className={cn(INPUT_CLS, 'erp-select')}
                        value={doc.kind}
                        onChange={(e) => patch(doc.key, { kind: e.target.value as OpeningKind })}
                      >
                        <option value="invoice">{copy.document}</option>
                        <option value="credit">Credit</option>
                      </select>
                    </td>
                    <td className={CELL}>
                      <TextInput
                        aria-label={`${name} number`}
                        {...described}
                        autoComplete="off"
                        maxLength={64}
                        value={doc.number}
                        onChange={(e) => patch(doc.key, { number: e.target.value })}
                      />
                    </td>
                    <td className={CELL}>
                      <TextInput
                        type="date"
                        aria-label={`${name} date`}
                        {...described}
                        max={cutoverDate || undefined}
                        value={doc.date}
                        onChange={(e) => patch(doc.key, { date: e.target.value })}
                      />
                    </td>
                    <td className={CELL}>
                      <TextInput
                        type="date"
                        aria-label={`${name} due date`}
                        {...described}
                        min={doc.date || undefined}
                        value={doc.due_date}
                        onChange={(e) => patch(doc.key, { due_date: e.target.value })}
                      />
                    </td>
                    <td className={CELL}>
                      <TextInput
                        aria-label={`${name} amount still open`}
                        {...described}
                        inputMode="decimal"
                        autoComplete="off"
                        className="text-end tabular-nums"
                        value={doc.amount}
                        onChange={(e) => patch(doc.key, { amount: e.target.value })}
                      />
                    </td>
                    <td className={CELL}>
                      <TextInput
                        aria-label={`${name} currency`}
                        autoComplete="off"
                        maxLength={3}
                        className="uppercase"
                        placeholder={base}
                        value={doc.currency}
                        onChange={(e) => {
                          const currency = e.target.value;
                          const norm = currency.trim().toUpperCase();
                          patch(
                            doc.key,
                            !norm || norm === normalizedBase
                              ? { currency, rate: '' }
                              : { currency },
                          );
                        }}
                      />
                    </td>
                    <td className={CELL}>
                      <TextInput
                        aria-label={`${name} exchange rate`}
                        inputMode="decimal"
                        autoComplete="off"
                        className="text-end tabular-nums"
                        disabled={!foreignRow}
                        title={
                          foreignRow
                            ? `${base} for one ${doc.currency.toUpperCase()}. Leave it empty to use your rate on the cutover date.`
                            : undefined
                        }
                        value={foreignRow ? doc.rate : ''}
                        onChange={(e) => patch(doc.key, { rate: e.target.value })}
                      />
                    </td>
                    <td className={CELL}>
                      <RemoveRowButton
                        label={`Remove ${name.toLowerCase()}`}
                        onClick={() => onChange(documents.filter((d) => d.key !== doc.key))}
                      />
                    </td>
                  </tr>
                );
              })}
            </tbody>
            <tfoot>
              <tr className={cn(chromeText.sm, 'border-t border-edge2 bg-panel2')}>
                <td colSpan={5} className={CELL}>
                  <Btn
                    size="xs"
                    variant="quiet"
                    icon={<PlusIcon className="size-3" />}
                    onClick={add}
                  >
                    {copy.add}
                  </Btn>
                </td>
                <td className={cn(CELL, 'erp-num font-semibold text-ink')}>{money(total)}</td>
                <td colSpan={3} className={cn(CELL, chromeText.xs, 'text-ink3')}>
                  {foreign > 0 && `and ${countOf(foreign, 'document')} in other currencies`}
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
      <OpeningPager view={view} noun="documents" />
    </ErpSection>
  );
}

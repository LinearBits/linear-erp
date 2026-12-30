import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { FileUpIcon, ListPlusIcon } from 'lucide-react';
import {
  Btn,
  Button,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  useToast,
} from '@linearbits/sdk/ui';
import { readCsvFile } from '@erp/kit/csvBytes';
import { countOf, formatMoney } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { PAY_ITEMS_PATH } from '../lib/paths';
import {
  PAY_ITEM_COLUMNS,
  PAY_ITEM_TEMPLATE,
  payItemSummary,
  readPayItemFile,
  type PayItemFile,
  type PayItemRow,
} from '../lib/payItemImport';

interface Chosen extends PayItemFile {
  readonly name: string;
  /** Chosen with the file, so pressing Import twice writes it once. */
  readonly importId: string;
}

interface ImportAnswer {
  readonly created: number;
  readonly already_imported?: boolean;
  readonly errors?: readonly { readonly row: number; readonly message: string }[];
}

type Problem = PayItemFile['problems'][number];
type PreviewRow = PayItemRow & { readonly row: number; readonly duplicate: boolean };

const PROBLEM_COLUMNS: readonly DataTableColumn<Problem>[] = [
  { key: 'row', header: 'Row', render: (p) => p.row },
  { key: 'message', header: 'What to fix', render: (p) => p.message, wrap: true },
];

/** Reads a spreadsheet of bonuses, commissions and penalties into draft pay items. */
export default function ImportPayItemsPage() {
  const companyId = useErpCompanyId();
  const can = useErpCan();
  if (!companyId || !can('payroll_runs:create')) {
    return (
      <ErpPage title="Import pay items" icon={FileUpIcon}>
        <Notice
          title={
            companyId ? 'Payroll creation access required' : 'Open a company to import pay items'
          }
        />
      </ErpPage>
    );
  }
  return <PayItemImport key={companyId} />;
}

function PayItemImport() {
  const toast = useToast();
  const currency = useErpCurrency();
  const input = useRef<HTMLInputElement>(null);
  const inFlight = useRef(false);
  const [file, setFile] = useState<Chosen | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<number | null>(null);
  const [query, setQuery] = useState('');
  const [kind, setKind] = useState('');
  const [acknowledged, setAcknowledged] = useState(false);
  const summary = useMemo(() => (file ? payItemSummary(file, currency) : null), [file, currency]);
  const matches = matchTerms(query);
  const preview = (file?.rows ?? [])
    .map((item, index) => {
      const row = file!.sourceRows[index]!;
      return { ...item, row, duplicate: summary?.duplicates.has(row) ?? false };
    })
    .filter(
      (item) =>
        matches(item.employee, item.name, item.reason, item.effective_date) &&
        (!kind || (kind === 'duplicates' ? item.duplicate : kind === item.kind)),
    );
  const requiresReview = Boolean(summary?.duplicates.size && !acknowledged);
  const clearFilters = () => {
    setQuery('');
    setKind('');
  };

  const columns = useMemo<readonly DataTableColumn<PreviewRow>[]>(
    () => [
      { key: 'row', header: 'Row', render: (r) => (r.duplicate ? `${r.row} · Duplicate` : r.row) },
      { key: 'employee', header: 'Employee', render: (r) => r.employee },
      { key: 'name', header: 'What for', render: (r) => r.name },
      {
        key: 'kind',
        header: 'Effect on pay',
        render: (r) => (r.kind === 'deduction' ? 'Comes off pay' : 'Adds to pay'),
      },
      {
        key: 'amount',
        header: 'Amount',
        align: 'right',
        render: (r) => formatMoney(r.amount, currency),
      },
      { key: 'date', header: 'Due from', render: (r) => r.effective_date },
      {
        key: 'tax',
        header: 'Tax treatment',
        render: (r) =>
          r.kind === 'earning'
            ? (r.is_taxable ?? true)
              ? 'Taxed'
              : 'Not taxed'
            : r.is_taxable
              ? 'Before tax'
              : 'After tax',
      },
      {
        key: 'destination',
        header: 'Deduction destination',
        render: (r) =>
          r.kind === 'earning' ? '—' : r.books_to === 'withheld' ? 'Paid over' : 'Company',
      },
      { key: 'notes', header: 'Notes', render: (r) => r.reason || '—', wrap: true },
    ],
    [currency],
  );

  const choose = async (picked: File | undefined) => {
    if (!picked || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError(null);
    setCreated(null);
    setFile(null);
    setAcknowledged(false);
    clearFilters();
    try {
      setFile({
        ...readPayItemFile(await readCsvFile(picked), currency),
        name: picked.name,
        importId: crypto.randomUUID(),
      });
    } catch {
      setFile(null);
      setError('This file could not be read. Save it as CSV and choose it again.');
    } finally {
      inFlight.current = false;
      setBusy(false);
      if (input.current) input.current.value = '';
    }
  };

  const save = async () => {
    if (!file || busy || inFlight.current || requiresReview || file.rows.length === 0) return;
    inFlight.current = true;
    setBusy(true);
    setError(null);
    try {
      const answer = await callErpFunction<ImportAnswer>('importPayrollPayItems', {
        import_id: file.importId,
        rows: file.rows,
      });
      if (answer.errors?.length) {
        // The server counts pay items from 1; the file's first row is its header.
        setFile({
          ...file,
          rows: [],
          problems: answer.errors.map((e) => ({
            row: file.sourceRows[e.row - 1] ?? e.row + 1,
            message: e.message,
          })),
        });
        return;
      }
      invalidateErpResources('entity:PayrollPayItem:');
      setCreated(answer.already_imported ? file.rows.length : answer.created);
      setFile(null);
      if (input.current) input.current.value = '';
      toast.push(
        answer.already_imported
          ? 'This import was already recorded.'
          : 'Pay items added as drafts. Someone else approves them.',
        'success',
      );
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The file was not imported.');
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  };

  return (
    <ErpPage
      icon={FileUpIcon}
      eyebrow="Payroll"
      title="Import pay items"
      description="Add many bonuses, commissions, or penalties at once from a spreadsheet saved as CSV."
      actions={
        <Button asChild variant="quiet" size="sm">
          <Link to={PAY_ITEMS_PATH}>
            <ListPlusIcon aria-hidden="true" className="size-3.5" />
            Pay items
          </Link>
        </Button>
      }
    >
      <ErpStack>
        {created !== null && (
          <Notice
            badge="Done"
            badgeTone="success"
            title={`${countOf(created, 'pay item')} added as drafts`}
            description="Someone other than you approves them on Pay items. Then the next payroll run pays them."
          />
        )}
        <ErpSection
          title="Choose the file"
          icon={FileUpIcon}
          landmark
          padded
          description="One row per amount. Name the employee by number, email, or full name."
        >
          <ErpStack tight>
            {error && <ErpFormError>{error}</ErpFormError>}
            <ErpToolbar
              label="Pay items file"
              align="end"
              start={
                <Field label="CSV file" hint={`Columns: ${PAY_ITEM_COLUMNS.join(', ')}.`}>
                  <input
                    ref={input}
                    type="file"
                    accept=".csv,text/csv"
                    disabled={busy}
                    className={cn(chromeText.sm, 'w-full text-ink')}
                    onChange={(e) => void choose(e.target.files?.[0])}
                  />
                </Field>
              }
              end={
                <ReportCsvButton
                  csvOnly
                  title="Pay items template"
                  fileName="pay-items-template.csv"
                  label="Template"
                  header={PAY_ITEM_COLUMNS}
                  rows={() => PAY_ITEM_TEMPLATE}
                />
              }
            />
          </ErpStack>
        </ErpSection>

        {file && file.problems.length > 0 && (
          <ErpSection
            title="Fix these rows"
            landmark
            count={file.problems.length}
            description={`Nothing was added from ${file.name}. Correct the file, then choose it again.`}
            actions={
              <ReportCsvButton
                csvOnly
                title="Pay item import errors"
                label="Download errors"
                header={['Row', 'What to fix']}
                rows={() => file.problems.map((problem) => [problem.row, problem.message])}
              />
            }
          >
            <DataTable
              label="Rows to fix"
              columns={PROBLEM_COLUMNS}
              rows={file.problems}
              rowKey={(p, index) => `${p.row}:${index}`}
              empty={{ title: 'Nothing to fix' }}
            />
          </ErpSection>
        )}

        {file && summary && file.rows.length > 0 && (
          <ErpSection
            title="Check the pay items"
            landmark
            count={file.rows.length}
            description={file.name}
            actions={
              <Btn
                variant="primary"
                size="sm"
                loading={busy}
                disabled={requiresReview}
                onClick={() => void save()}
              >
                {busy ? 'Adding…' : `Add ${countOf(file.rows.length, 'pay item')}`}
              </Btn>
            }
          >
            <div className={cn(chromeText.sm, 'flex flex-wrap gap-3 px-3 py-2 text-ink2')}>
              <span>Additions {formatMoney(summary.pay, currency)}</span>
              <span>Deductions {formatMoney(summary.deductions, currency)}</span>
              <span className="font-medium text-ink">
                Before tax {formatMoney(summary.difference, currency)}
              </span>
            </div>
            {summary.duplicates.size > 0 && (
              <label className={cn(chromeText.sm, 'flex items-center gap-2 px-3 py-2 text-warn')}>
                <input
                  type="checkbox"
                  checked={acknowledged}
                  disabled={busy}
                  onChange={(event) => setAcknowledged(event.target.checked)}
                />
                I reviewed the {countOf(summary.duplicates.size, 'duplicate row')} and want to
                import them all.
              </label>
            )}
            <ErpToolbar
              label="Review rows"
              start={
                <>
                  <SearchField
                    label="Search pay items"
                    placeholder="Employee, item, date or notes"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-full max-w-xs"
                    slashFocus
                  />
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Show pay items"
                    value={kind}
                    onChange={(event) => setKind(event.target.value)}
                  >
                    <option value="">All items</option>
                    <option value="earning">Additions</option>
                    <option value="deduction">Deductions</option>
                    {summary.duplicates.size > 0 && (
                      <option value="duplicates">Duplicate rows</option>
                    )}
                  </select>
                  <span className={cn(chromeText.sm, 'text-ink3')}>
                    {preview.length} of {file.rows.length} shown · Import includes every row
                  </span>
                </>
              }
            />
            <DataTable
              label="Pay items in the file"
              columns={columns}
              rows={preview}
              rowKey={(row) => String(row.row)}
              empty={noMatchesEmpty({
                title: 'No matching pay items',
                hint: 'Clear the filters to see the whole file.',
                onClear: clearFilters,
              })}
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}

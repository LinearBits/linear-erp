import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { FileUpIcon, ListPlusIcon } from 'lucide-react';
import { Btn, Button, chromeText, cn, Field, Notice, useToast } from '@linearbits/sdk/ui';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCompanyId, useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { PAY_ITEMS_PATH } from '../lib/paths';
import {
  PAY_ITEM_COLUMNS,
  PAY_ITEM_TEMPLATE,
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

const PROBLEM_COLUMNS: readonly DataTableColumn<Problem>[] = [
  { key: 'row', header: 'Row', render: (p) => p.row },
  { key: 'message', header: 'What to fix', render: (p) => p.message, wrap: true },
];

/** Reads a spreadsheet of bonuses, commissions and penalties into draft pay items. */
export default function ImportPayItemsPage() {
  const toast = useToast();
  const currency = useErpCurrency();
  const companyId = useErpCompanyId();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<Chosen | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<number | null>(null);

  const columns = useMemo<readonly DataTableColumn<PayItemRow>[]>(
    () => [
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
    ],
    [currency],
  );

  const choose = async (picked: File | undefined) => {
    setError(null);
    setCreated(null);
    if (!picked) return;
    try {
      setFile({
        ...readPayItemFile(await picked.text()),
        name: picked.name,
        importId: crypto.randomUUID(),
      });
    } catch {
      setFile(null);
      setError('This file could not be read. Save it as CSV and choose it again.');
    }
  };

  const save = async () => {
    if (!file || busy || file.rows.length === 0) return;
    setBusy(true);
    setError(null);
    try {
      const answer = await callErpFunction<ImportAnswer>('importPayrollPayItems', {
        company_id: companyId,
        import_id: file.importId,
        rows: file.rows,
      });
      if (answer.errors?.length) {
        // The server counts pay items from 1; the file's first row is its header.
        setFile({
          ...file,
          rows: [],
          problems: answer.errors.map((e) => ({ row: e.row + 1, message: e.message })),
        });
        return;
      }
      invalidateErpResources('entity:PayrollPayItem:');
      setCreated(answer.already_imported ? file.rows.length : answer.created);
      setFile(null);
      if (input.current) input.current.value = '';
      toast.push('Pay items added as drafts. Someone else approves them.', 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The file was not imported.');
    } finally {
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
          >
            <DataTable
              label="Rows to fix"
              columns={PROBLEM_COLUMNS}
              rows={file.problems}
              rowKey={(p) => String(p.row)}
              empty={{ title: 'Nothing to fix' }}
            />
          </ErpSection>
        )}

        {file && file.rows.length > 0 && (
          <ErpSection
            title="Check the pay items"
            landmark
            count={file.rows.length}
            description={file.name}
            actions={
              <Btn variant="primary" size="sm" loading={busy} onClick={() => void save()}>
                {busy ? 'Adding…' : `Add ${countOf(file.rows.length, 'pay item')}`}
              </Btn>
            }
          >
            <DataTable
              label="Pay items in the file"
              columns={columns}
              rows={file.rows}
              rowKey={(_, i) => String(i)}
              empty={{ title: 'No pay items' }}
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}

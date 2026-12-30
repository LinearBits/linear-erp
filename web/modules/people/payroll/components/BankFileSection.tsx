import { useRef } from 'react';
import { AlertTriangleIcon, LandmarkIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { countOf, formatList } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import type { ErpFieldOption } from '@erp/kit/entity';
import { BANK_FILE_HEADER, bankFileRows, type BankFile, type BankTransfer } from '../lib/payslip';

/**
 * A run's bank file: the net pay of whoever is not paid yet to their account
 * (or what one payment sent), read only once someone asks to prepare it, with
 * a CSV for the bank's upload.
 */
export function BankFileSection({
  runName,
  current = true,
  prepared,
  onPrepare,
  bank,
  money,
  choices = [],
  choice = '',
  onChoose,
}: {
  /** Names the CSV ("PR-0004"). */
  readonly runName: string;
  readonly current?: boolean;
  readonly prepared: boolean;
  readonly onPrepare: () => void;
  readonly bank: ErpResource<BankFile>;
  readonly money: (value: number) => string;
  /** What the file can be for (nobody paid yet, one payment); one or none shows no choice. */
  readonly choices?: readonly ErpFieldOption[];
  readonly choice?: string;
  readonly onChoose?: (value: string) => void;
}) {
  const file = bank.data;
  const error = bank.lastError ?? bank.error;
  const bodyRef = useRef<HTMLElement>(null);
  const landOnFile = useFocusRescue(bodyRef);
  const columns: DataTableColumn<BankTransfer>[] = [
    { key: 'name', header: 'Employee', render: (t) => t.name },
    { key: 'bank', header: 'Bank', render: (t) => t.bank || '—' },
    { key: 'account', header: 'Account', render: (t) => t.account || '—' },
    { key: 'amount', header: 'Amount', align: 'right', render: (t) => money(t.amount) },
  ];
  return (
    <ErpSection
      title="Bank file"
      icon={LandmarkIcon}
      padded
      actions={
        file && prepared && current && !error && !bank.loading ? (
          <ReportCsvButton
            csvOnly
            title={`Bank file ${runName}`}
            header={BANK_FILE_HEADER}
            rows={() => bankFileRows(file)}
            disabled={file.transfers.length === 0}
          />
        ) : undefined
      }
    >
      {!prepared ? (
        <ErpToolbar
          label="Bank file"
          start={
            <p className={cn(chromeText.sm, 'text-ink2')}>
              Each employee’s net pay to their bank account, ready for the bank’s upload.
            </p>
          }
          end={
            <Btn
              size="sm"
              icon={<LandmarkIcon className="size-3.5" />}
              onClick={() => {
                landOnFile(bodyRef);
                onPrepare();
              }}
            >
              Prepare bank file
            </Btn>
          }
        />
      ) : (
        <ErpStack
          tight
          ref={bodyRef}
          role="group"
          aria-label="Bank file"
          tabIndex={-1}
          className={focusRing}
        >
          {choices.length > 1 && (
            <Field label="Transfers for" className="w-full sm:w-96">
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={choice}
                onChange={(e) => onChoose?.(e.target.value)}
              >
                {choices.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {error ? (
            <LoadFailed
              bare
              title="Could not load the bank file."
              error={error}
              onRetry={bank.reload}
            />
          ) : !file ? (
            <Skeleton ariaLabel="Preparing the bank file" className="h-24 w-full" />
          ) : (
            <>
              {file.withoutAccount.length > 0 && (
                <p
                  role="alert"
                  className={cn(
                    chromeText.sm,
                    'flex items-start gap-2 rounded-[var(--radius)] border border-warn bg-warnbg px-2.5 py-2 text-warn',
                  )}
                >
                  <AlertTriangleIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
                  {`${countOf(file.withoutAccount.length, 'employee')} without a bank account, paid another way: ${formatList(
                    file.withoutAccount.map((t) => `${t.name} (${money(t.amount)})`),
                  )}.`}
                </p>
              )}
              <DataTable
                label="Bank transfers"
                columns={columns}
                rows={file.transfers}
                rowKey={(t, i) => `${t.employeeId}-${i}`}
                empty={{
                  icon: <LandmarkIcon />,
                  title: 'No transfers',
                  hint: 'Nobody here is still owed money by bank, or their records have no bank account.',
                }}
                footer={
                  <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                    <th scope="row" colSpan={3} className="text-start font-semibold">
                      {`Total of ${countOf(file.transfers.length, 'transfer')}`}
                    </th>
                    <td className="erp-num">{money(file.total)}</td>
                  </tr>
                }
              />
            </>
          )}
        </ErpStack>
      )}
    </ErpSection>
  );
}

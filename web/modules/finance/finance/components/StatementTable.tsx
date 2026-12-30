import { useMemo, type ReactNode } from 'react';
import { ArrowDownRightIcon, ArrowUpRightIcon, FileBarChartIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { currencyMinorUnits, formatChange, formatMoney } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { amountChange, type StatementLine } from '../lib/statementLines';

/** A percent change, green when it is good news (a cost falling, anything else rising). */
function ChangeText({
  change,
  costly = false,
}: {
  readonly change: number | null;
  readonly costly?: boolean | undefined;
}) {
  if (change === null || !Number.isFinite(change)) return <span className="text-ink3">—</span>;
  const up = change >= 0;
  const good = Math.abs(change) < 0.05 ? null : up !== costly;
  const Icon = up ? ArrowUpRightIcon : ArrowDownRightIcon;
  return (
    <span
      className={cn(
        'inline-flex items-center justify-end gap-0.5 tabular-nums',
        good === null ? 'text-ink3' : good ? 'text-good' : 'text-bad',
      )}
    >
      <Icon aria-hidden="true" className="size-3" />
      <span className="sr-only">{up ? 'Up' : 'Down'}</span>
      {formatChange(change)}
    </span>
  );
}

function LineLabel({ line }: { readonly line: StatementLine }): ReactNode {
  switch (line.kind) {
    case 'heading':
      return (
        <span
          className={cn(
            chromeText.xs,
            'font-semibold tracking-wide text-[var(--eh-ink,var(--text))] uppercase',
          )}
        >
          {line.label}
        </span>
      );
    case 'line':
      return <span className="ps-3 text-ink2">{line.label}</span>;
    case 'subtotal':
      return <span className="font-medium text-ink">{line.label}</span>;
    case 'total':
      return <span className="font-semibold text-ink">{line.label}</span>;
  }
}

/**
 * A statement as a titled table: its lines, the amount for the period, and
 * the comparison column with the change when there is one.
 */
export function StatementTable({
  label,
  lines,
  currency,
  currentHeader,
  previousHeader,
  showAmountChange,
  loading,
  failed,
}: {
  readonly label: string;
  readonly lines: readonly StatementLine[];
  readonly currency: string | undefined;
  readonly currentHeader: string;
  /** The comparison column's heading; omit for no comparison. */
  readonly previousHeader?: string | undefined;
  readonly showAmountChange?: boolean | undefined;
  readonly loading: boolean;
  readonly failed: boolean;
}) {
  const columns = useMemo<DataTableColumn<StatementLine>[]>(() => {
    const amount = (value: number | null, line: StatementLine) => {
      if (value === null) return null;
      const text = formatMoney(value, currency);
      if (line.kind === 'total') return <span className="font-semibold text-ink">{text}</span>;
      if (line.kind === 'subtotal') return <span className="font-medium text-ink">{text}</span>;
      return <span className={value < 0 ? 'text-bad' : undefined}>{text}</span>;
    };
    return [
      { key: 'label', header: 'Line', render: (line) => <LineLabel line={line} /> },
      {
        key: 'current',
        header: currentHeader,
        align: 'right',
        render: (line) => amount(line.current, line),
      },
      ...(previousHeader !== undefined
        ? ([
            {
              key: 'previous',
              header: previousHeader,
              align: 'right',
              render: (line) => (
                <span className="text-ink3">
                  {line.previous === null ? null : formatMoney(line.previous, currency)}
                </span>
              ),
            },
            {
              key: 'change',
              header: showAmountChange ? 'Change amount' : 'Change',
              align: 'right',
              render: (line) =>
                line.kind === 'heading' ? null : showAmountChange ? (
                  amount(amountChange(line, currencyMinorUnits(currency)), line)
                ) : (
                  <ChangeText change={line.change} costly={line.costly} />
                ),
            },
          ] satisfies DataTableColumn<StatementLine>[])
        : []),
    ];
  }, [currency, currentHeader, previousHeader, showAmountChange]);

  return (
    <ErpSection
      id="statement"
      title="Statement"
      description={previousHeader ? `${currentHeader} against ${previousHeader}` : currentHeader}
      landmark
      resetKeys={[currentHeader, previousHeader]}
    >
      <DataTable
        label={label}
        columns={columns}
        rows={lines}
        rowKey={(line) => line.key}
        loading={loading}
        failed={failed}
        empty={{
          icon: <FileBarChartIcon />,
          title: 'Nothing posted in this period',
          hint: 'Lines appear once journals dated inside the period are posted.',
        }}
      />
    </ErpSection>
  );
}

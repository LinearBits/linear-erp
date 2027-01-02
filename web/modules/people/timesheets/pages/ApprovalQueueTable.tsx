import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { CheckCheckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayRangeLabel } from '@erp/kit/days';
import { showingOf } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { NoMatches } from '@erp/components/HubParts';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { DetailRow } from '@erp/components/DetailRow';
import { Timestamp } from '@erp/components/Timestamp';
import { sumHours, timesheetLink, type QueuedSheet, type QueueSort } from '../lib/approvals';
import { hoursLabel } from '../lib/format';

/** The submitted timesheets shown, each approved or sent back from its row. */
export function ApprovalQueueTable({
  rows,
  queueSize,
  hours,
  nameOf,
  onChain,
  canDecide,
  canDecideRow,
  working,
  busy,
  onApprove,
  onSendBack,
  loading,
  failed,
  sort,
  onSort,
  onOpen,
  activeKey,
  review,
  query,
  onClearFilters,
}: {
  readonly rows: readonly QueuedSheet[];
  /** Timesheets waiting before the search and filters narrow them. */
  readonly queueSize: number;
  /** Hours per timesheet; null while they cannot be read. */
  readonly hours: ReadonlyMap<string, number> | null;
  readonly nameOf: (employeeId: string) => string;
  readonly onChain: (sheet: QueuedSheet) => boolean;
  readonly canDecide: boolean;
  readonly canDecideRow?: ((sheet: QueuedSheet) => boolean) | undefined;
  /** The timesheet being approved from its row. */
  readonly working: string | null;
  readonly busy: boolean;
  readonly onApprove: (sheet: QueuedSheet) => void;
  readonly onSendBack: (sheet: QueuedSheet) => void;
  readonly loading: boolean;
  readonly failed: boolean;
  readonly sort: QueueSort;
  readonly onSort: (next: string | undefined) => void;
  readonly onOpen: (sheet: QueuedSheet) => void;
  /** The keyboard cursor's row. */
  readonly activeKey: string | null;
  readonly review?:
    | {
        select: (id: string) => void;
        entries: (sheet: QueuedSheet) => ReactNode;
      }
    | undefined;
  readonly query: string;
  /** Clears the search, the week, and the approval-chain filter. */
  readonly onClearFilters: () => void;
}) {
  if (!loading && !failed && rows.length === 0 && queueSize > 0) {
    return (
      <NoMatches
        query={query}
        title={query.trim() ? undefined : 'No timesheets match'}
        hint="Clear the search, pick another week, or show approval-chain timesheets."
        onClear={onClearFilters}
        bare
      />
    );
  }
  const locked = working !== null || busy;
  const columns: DataTableColumn<QueuedSheet>[] = [
    {
      key: 'employee',
      header: 'Employee',
      sortable: true,
      render: (s) => (
        <span className="flex min-w-0 flex-col">
          <Link
            to={timesheetLink(s.id)}
            className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
          >
            {nameOf(s.employeeId)}
          </Link>
          {s.name && <span className={cn(chromeText.xs, 'truncate text-ink3')}>{s.name}</span>}
        </span>
      ),
    },
    {
      key: 'period',
      header: 'Period',
      sortable: true,
      render: (s) => (s.start ? dayRangeLabel(s.start, s.end ?? s.start) : '—'),
    },
    {
      key: 'hours',
      header: 'Hours',
      align: 'right',
      sortable: hours !== null,
      render: (s) => (
        <span className="erp-num">{hours ? hoursLabel(hours.get(s.id) ?? 0) : '—'}</span>
      ),
    },
    {
      key: 'submitted',
      header: 'Submitted',
      sortable: true,
      render: (s) =>
        Number.isFinite(Date.parse(s.submittedAt)) ? <Timestamp value={s.submittedAt} /> : '—',
    },
    {
      key: 'actions',
      header: 'Decision',
      headerHidden: true,
      align: 'right',
      render: (s) =>
        onChain(s) ? (
          <Chip tone="accent" icon={null}>
            On approval chain
          </Chip>
        ) : canDecide && (canDecideRow ? canDecideRow(s) : true) ? (
          <span data-print="hide" className="inline-flex justify-end gap-1">
            <Btn
              size="xs"
              variant="primary"
              disabled={locked && working !== s.id}
              loading={working === s.id}
              aria-label={`Approve ${nameOf(s.employeeId)}’s timesheet`}
              onClick={(event) => {
                event.stopPropagation();
                onApprove(s);
              }}
            >
              {working === s.id ? 'Approving…' : 'Approve'}
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              disabled={locked}
              aria-label={`Send back ${nameOf(s.employeeId)}’s timesheet`}
              onClick={(event) => {
                event.stopPropagation();
                onSendBack(s);
              }}
            >
              Send back
            </Btn>
          </span>
        ) : null,
    },
  ];
  if (review && rows.length > 0)
    return (
      <ReviewQueue
        label="Submitted timesheets"
        items={rows}
        itemKey={(sheet) => sheet.id}
        activeIndex={Math.max(
          0,
          rows.findIndex((sheet) => sheet.id === activeKey),
        )}
        onSelect={(index) => {
          const sheet = rows[index];
          if (sheet) review.select(sheet.id);
        }}
        summary={(sheet) => ({
          title: nameOf(sheet.employeeId),
          subtitle: [
            sheet.name,
            sheet.start ? dayRangeLabel(sheet.start, sheet.end ?? sheet.start) : 'No period',
          ]
            .filter(Boolean)
            .join(' · '),
          meta: hours ? hoursLabel(hours.get(sheet.id) ?? 0) : '',
          tone: onChain(sheet) ? 'accent' : 'warn',
        })}
      >
        {(sheet) => (
          <>
            <dl className={cn(chromeText.sm, 'mb-3')}>
              {columns
                .filter((column) => column.key !== 'actions')
                .map((column) => (
                  <DetailRow key={column.key} property={column.header}>
                    {column.render(sheet)}
                  </DetailRow>
                ))}
            </dl>
            {review.entries(sheet)}
            <div className="erp-review__actions flex justify-end">
              {columns.find((column) => column.key === 'actions')?.render(sheet)}
            </div>
          </>
        )}
      </ReviewQueue>
    );
  return (
    <DataTable
      label="Submitted timesheets"
      columns={columns}
      rows={rows}
      rowKey={(s) => s.id}
      loading={loading}
      failed={failed}
      sort={sort}
      onSort={onSort}
      onRowActivate={onOpen}
      activeKey={activeKey}
      footer={
        <tr>
          <th
            scope="row"
            colSpan={2}
            className={cn(chromeText.xs, 'text-start font-semibold text-ink2')}
          >
            {showingOf(rows.length, queueSize, 'timesheet')}
          </th>
          <td className="text-end">
            <span className="erp-num">{hours ? hoursLabel(sumHours(rows, hours)) : '—'}</span>
          </td>
          <td colSpan={2} />
        </tr>
      }
      empty={{
        icon: <CheckCheckIcon />,
        title: 'Nothing waiting',
        hint: 'Timesheets submitted for approval show up here, week by week.',
      }}
    />
  );
}

import { useMemo, useRef, useState } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowUpFromLineIcon,
  FileSpreadsheetIcon,
  LockIcon,
  PlusIcon,
  ShoppingCartIcon,
  VaultIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDateTime, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { ShiftReportSheet } from '../components/ShiftReportSheet';
import { CashSheet, CloseTillSheet, OpenTillSheet } from '../components/TillSheets';
import { useTillHold } from '../lib/tillHold';
import { useOpenTills } from '../lib/usePos';

type Pending =
  | { readonly kind: 'open' }
  | { readonly kind: 'cash'; readonly session: ErpRecord; readonly direction: 'in' | 'out' }
  | { readonly kind: 'x-report'; readonly session: ErpRecord }
  | { readonly kind: 'z-report'; readonly session: ErpRecord }
  | { readonly kind: 'close'; readonly session: ErpRecord };

function text(value: unknown): string {
  return typeof value === 'string' && value.trim() ? value : '—';
}

const amount = (value: unknown) => Number(value) || 0;

interface TillTotals {
  readonly float: number;
  readonly sales: number;
  readonly count: number;
}

/** Open tills: every live cashier session, with pay in, pay out, and close. */
export default function TillsPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const tills = useOpenTills();
  const [pending, setPending] = useState<Pending | null>(null);
  const rows = useMemo(() => tills.data?.items ?? [], [tills.data]);
  const mayOpen = can('cashier_sessions:create');
  const mayMoveCash = can('cash_movements:create');
  const mayClose = can('cashier_sessions:edit');
  const holdOf = useTillHold();
  const money = (value: unknown) => formatMoney(amount(value), currency);
  const totals = useMemo(
    () =>
      rows.reduce<TillTotals>(
        (sum, r) => ({
          float: sum.float + amount(r['opening_balance']),
          sales: sum.sales + amount(r['total_sales']),
          count: sum.count + amount(r['total_transactions']),
        }),
        { float: 0, sales: 0, count: 0 },
      ),
    [rows],
  );
  const keyOf = (r: ErpRecord, i: number) => String(r.id ?? i);
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef);
  const openTill = () => setPending({ kind: 'open' });

  const columns: DataTableColumn<ErpRecord>[] = [
    { key: 'session_number', header: 'Session', render: (r) => text(r['session_number']) },
    { key: 'register_name', header: 'Register', render: (r) => text(r['register_name']) },
    { key: 'cashier_name', header: 'Cashier', render: (r) => text(r['cashier_name']) },
    {
      key: 'opened_at',
      header: 'Opened',
      render: (r) => (formatDateTime(r['opened_at']) ? <Timestamp value={r['opened_at']} /> : '—'),
    },
    {
      key: 'opening_balance',
      header: 'Float',
      align: 'right',
      render: (r) => money(r['opening_balance']),
    },
    { key: 'total_sales', header: 'Sales', align: 'right', render: (r) => money(r['total_sales']) },
    {
      key: '__actions',
      header: 'Actions',
      align: 'right',
      render: (r) => (
        <span data-print="hide" className="flex flex-wrap justify-end gap-1">
          {mayMoveCash && holdOf(r) === 'run' && (
            <>
              <Btn
                size="xs"
                icon={<ArrowDownToLineIcon className="size-3" />}
                onClick={(e) => {
                  e.stopPropagation();
                  setPending({ kind: 'cash', session: r, direction: 'in' });
                }}
              >
                Pay in
              </Btn>
              <Btn
                size="xs"
                icon={<ArrowUpFromLineIcon className="size-3" />}
                onClick={(e) => {
                  e.stopPropagation();
                  setPending({ kind: 'cash', session: r, direction: 'out' });
                }}
              >
                Pay out
              </Btn>
            </>
          )}
          <Btn
            size="xs"
            icon={<FileSpreadsheetIcon className="size-3" />}
            onClick={(e) => {
              e.stopPropagation();
              setPending({ kind: 'x-report', session: r });
            }}
          >
            X-Report
          </Btn>
          {mayClose && holdOf(r) !== 'look' && (
            <Btn
              size="xs"
              variant="danger"
              icon={<LockIcon className="size-3" />}
              onClick={(e) => {
                e.stopPropagation();
                setPending({ kind: 'close', session: r });
              }}
            >
              Close
            </Btn>
          )}
        </span>
      ),
    },
  ];

  const close = () => setPending(null);

  return (
    <ErpPage
      size="default"
      icon={WalletIcon}
      eyebrow="Point of sale"
      title="Open tills"
      description="Every cashier session still open: move cash in or out of a drawer, or count it and close the till."
      actions={
        <>
          <RefreshButton
            loading={tills.loading}
            onClick={tills.reload}
            updatedAt={tills.updatedAt}
          />
          {mayOpen && <NewButton label="Open a till" onClick={openTill} />}
        </>
      }
    >
      <ErpStack>
        {tills.error && (
          <LoadFailed
            title="Could not load the open tills."
            error={tills.error}
            onRetry={tills.reload}
          />
        )}
        {tills.loading && !tills.data ? (
          <KpiStripSkeleton count={3} />
        ) : (
          tills.data && (
            <KpiStrip label="Open till figures" busy={tills.loading}>
              <StatTile
                label="Open tills"
                value={formatCount(rows.length)}
                icon={WalletIcon}
                tone={rows.length > 0 ? 'good' : 'neutral'}
              />
              <StatTile
                label="Floats in drawers"
                value={formatMoney(totals.float, currency)}
                hint="Opening cash across the open tills"
                icon={VaultIcon}
              />
              <StatTile
                label="Shift sales"
                value={formatMoney(totals.sales, currency)}
                hint={`${countOf(totals.count, 'sale')} so far`}
                icon={ShoppingCartIcon}
                tone="good"
              />
            </KpiStrip>
          )
        )}
        <div ref={listRef}>
          <ErpSection
            id="open-tills"
            title="Open tills"
            icon={WalletIcon}
            description="Pay cash in or out of a drawer, or count it and close the till."
            count={tills.data ? rows.length : undefined}
            landmark
          >
            <DataTable
              label="Open tills"
              columns={columns}
              rows={rows}
              rowKey={keyOf}
              loading={tills.loading}
              failed={tills.error !== null}
              footer={
                rows.length > 1 ? (
                  <tr>
                    <th scope="row" colSpan={4} className="text-start font-medium">
                      {countOf(rows.length, 'open till')}
                    </th>
                    <td className="erp-num">{formatMoney(totals.float, currency)}</td>
                    <td className="erp-num">{formatMoney(totals.sales, currency)}</td>
                    <td />
                  </tr>
                ) : undefined
              }
              empty={{
                icon: <WalletIcon />,
                title: 'No till is open',
                hint: 'Open a till to start taking sales.',
                ...(mayOpen
                  ? {
                      action: (
                        <Btn
                          size="xs"
                          variant="primary"
                          icon={<PlusIcon className="size-3" />}
                          onClick={openTill}
                        >
                          Open a till
                        </Btn>
                      ),
                    }
                  : {}),
              }}
            />
          </ErpSection>
        </div>

        <CustomWidgetsSection dashboardKey="pos" currency={currency} />
      </ErpStack>
      {pending?.kind === 'open' && <OpenTillSheet onClose={close} />}
      {pending?.kind === 'cash' && (
        <CashSheet session={pending.session} direction={pending.direction} onClose={close} />
      )}
      {pending?.kind === 'close' && (
        <CloseTillSheet
          session={pending.session}
          onClose={close}
          onClosed={(closed) => setPending({ kind: 'z-report', session: closed })}
        />
      )}
      {(pending?.kind === 'x-report' || pending?.kind === 'z-report') && (
        <ShiftReportSheet
          session={pending.session}
          mode={pending.kind === 'z-report' ? 'z' : 'x'}
          currency={currency}
          onClose={close}
        />
      )}
    </ErpPage>
  );
}

import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowUpFromLineIcon,
  FileSpreadsheetIcon,
  LockIcon,
  PlayIcon,
  PlusIcon,
  ShoppingCartIcon,
  VaultIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDateTime, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { StatTile } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { ShiftReportSheet } from '../components/ShiftReportSheet';
import { CashSheet, CloseTillSheet, OpenTillSheet } from '../components/TillSheets';
import { shiftLength } from '../lib/liveTills';
import { matchesTill, openTillTotals, tillFigure, TILL_SORT, TILL_SORTS } from '../lib/openTills';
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

const shownCount = (count: number | null) => (count === null ? 'Hidden' : formatCount(count));

/** Open tills: every live cashier session, with pay in, pay out, and close. */
export default function TillsPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const tills = useOpenTills();
  const [pending, setPending] = useState<Pending | null>(null);
  const [query, setQuery] = useQueryText('q');
  const [actionable, setActionable] = useQueryParam('actionable', '');
  const [sort, setSort] = useQueryParam('sort', '', { allowed: TILL_SORTS });
  const [now, setNow] = useState(Date.now);
  const rows = useMemo(() => tills.data?.items ?? [], [tills.data]);
  const partial = Boolean(tills.data && (tills.data.capped || tills.data.total > rows.length));
  useEffect(() => {
    if (!rows.length) return;
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, [rows.length]);
  const mayOpen = can('cashier_sessions:create');
  const mayMoveCash = can('cash_movements:create');
  const mayClose = can('cashier_sessions:edit');
  const holdOf = useTillHold();
  const actionsFor = (row: ErpRecord) => {
    const hold = holdOf(row);
    return { move: mayMoveCash && hold === 'run', close: mayClose && hold !== 'look' };
  };
  const term = query.trim().toLowerCase();
  const onlyActionable = actionable === '1';
  const filtered = Boolean(term || onlyActionable);
  const visible = sortRowsBy(
    rows.filter((row) => {
      if (!matchesTill(row, term)) return false;
      if (!onlyActionable) return true;
      const actions = actionsFor(row);
      return actions.move || actions.close;
    }),
    sort,
    TILL_SORT,
  );
  const money = (value: number | null) =>
    value === null ? 'Hidden' : formatMoney(value, currency);
  const totals = openTillTotals(rows, currency);
  const subtotal = filtered ? openTillTotals(visible, currency) : totals;
  const keyOf = (r: ErpRecord, i: number) => String(r.id ?? i);
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef);
  const openTill = () => setPending({ kind: 'open' });

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'session_number',
      header: 'Session',
      sortable: true,
      render: (r) => text(r['session_number']),
    },
    {
      key: 'register_name',
      header: 'Register',
      sortable: true,
      render: (r) => text(r['register_name']),
    },
    {
      key: 'cashier_name',
      header: 'Cashier',
      sortable: true,
      render: (r) => text(r['cashier_name']),
    },
    {
      key: 'opened_at',
      header: 'Opened',
      sortable: true,
      render: (r) =>
        formatDateTime(r['opened_at']) ? (
          <span className="flex flex-col">
            <Timestamp value={r['opened_at']} />
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {shiftLength(r['opened_at'], now)}
            </span>
          </span>
        ) : (
          '—'
        ),
    },
    {
      key: 'opening_balance',
      header: 'Float',
      sortable: true,
      align: 'right',
      render: (r) => money(tillFigure(r['opening_balance'])),
    },
    {
      key: 'total_transactions',
      header: 'Transactions',
      sortable: true,
      align: 'right',
      render: (r) => shownCount(tillFigure(r['total_transactions'])),
    },
    {
      key: 'total_sales',
      header: 'Sales',
      sortable: true,
      align: 'right',
      render: (r) => money(tillFigure(r['total_sales'])),
    },
    {
      key: '__actions',
      header: 'Actions',
      align: 'right',
      render: (r) => (
        <span data-print="hide" className="flex flex-wrap justify-end gap-1">
          {holdOf(r) === 'run' && typeof r.id === 'string' && (
            <ButtonLink
              size="xs"
              variant="primary"
              to={`${erpModulePath('pos', 'sell')}?till=${encodeURIComponent(r.id)}`}
              icon={<PlayIcon className="size-3" />}
            >
              Sell
            </ButtonLink>
          )}
          {actionsFor(r).move && (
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
          {actionsFor(r).close && (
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
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pos.session.open', title: 'POS session open policy' }}
          >
            Open till policy
          </LogicFlowButton>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pos.session.close', title: 'POS session close policy' }}
          >
            Close till policy
          </LogicFlowButton>
          <RefreshButton
            loading={tills.loading}
            onClick={tills.reload}
            updatedAt={tills.updatedAt}
          />
          <ButtonLink
            variant="ghost"
            to={erpModulePath('pos', 'sell')}
            icon={<ShoppingCartIcon className="size-3.5" />}
          >
            Sell
          </ButtonLink>
          {mayOpen && <NewButton label="Open a till" onClick={openTill} />}
        </>
      }
    >
      <ErpStack tight>
        {(tills.lastError || tills.error) && (
          <LoadFailed
            title={
              tills.data ? 'Could not refresh the open tills.' : 'Could not load the open tills.'
            }
            error={tills.lastError || tills.error}
            onRetry={tills.reload}
          />
        )}
        {partial && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            {tills.data && tills.data.total > rows.length
              ? `Showing ${formatCount(rows.length)} of ${formatCount(tills.data.total)} open tills.`
              : 'The open till list is incomplete.'}{' '}
            Totals cover loaded tills only.
          </p>
        )}
        {tills.loading && !tills.data ? (
          <KpiStripSkeleton count={3} />
        ) : (
          tills.data && (
            <KpiStrip label="Open till figures" busy={tills.loading}>
              <StatTile
                label="Open tills"
                value={partial ? `At least ${formatCount(rows.length)}` : formatCount(rows.length)}
                icon={WalletIcon}
                tone={rows.length > 0 ? 'good' : 'neutral'}
              />
              <StatTile
                label="Floats in drawers"
                value={money(totals.float)}
                hint="Opening cash across the open tills"
                icon={VaultIcon}
              />
              <StatTile
                label="Shift sales"
                value={money(totals.sales)}
                hint={
                  totals.count === null
                    ? 'Transaction count hidden'
                    : `${countOf(totals.count, 'sale')} so far`
                }
                icon={ShoppingCartIcon}
                tone={totals.sales === null ? 'neutral' : 'good'}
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
            count={tills.data ? visible.length : undefined}
            resetKeys={[term, onlyActionable, sort]}
            actions={
              <div className="flex flex-wrap items-center gap-2">
                <SearchField
                  label="Search open tills"
                  placeholder="Session, register or cashier"
                  value={query}
                  onChange={setQuery}
                  className="w-56 max-w-full"
                  slashFocus
                />
                {(mayClose || mayMoveCash || onlyActionable) && (
                  <ErpSwitch
                    label="Can move cash or close"
                    checked={onlyActionable}
                    onChange={(on) => setActionable(on ? '1' : null)}
                  />
                )}
              </div>
            }
            landmark
          >
            <DataTable
              label="Open tills"
              columns={columns}
              rows={visible}
              rowKey={keyOf}
              sort={sort || undefined}
              onSort={(next) => setSort(next ?? null)}
              loading={tills.loading}
              failed={tills.error !== null}
              footer={
                visible.length > 1 || (filtered && visible.length > 0) ? (
                  <tr>
                    <th scope="row" colSpan={4} className="text-start font-medium">
                      {countOf(visible.length, 'open till')}
                      {filtered && ' shown'}
                    </th>
                    <td className="erp-num">{money(subtotal.float)}</td>
                    <td className="erp-num">{shownCount(subtotal.count)}</td>
                    <td className="erp-num">{money(subtotal.sales)}</td>
                    <td />
                  </tr>
                ) : undefined
              }
              empty={
                filtered
                  ? noMatchesEmpty({
                      query,
                      hint: 'Try another session, register or cashier, or clear the filters.',
                      onClear: () => {
                        setQuery('');
                        setActionable(null);
                      },
                    })
                  : {
                      icon: <WalletIcon />,
                      title: partial ? 'Open till list incomplete' : 'No till is open',
                      hint: partial
                        ? 'Refresh to check for open tills.'
                        : 'Open a till to start taking sales.',
                      ...(mayOpen && !partial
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
                    }
              }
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

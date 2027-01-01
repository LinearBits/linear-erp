import { useMemo, useState } from 'react';
import { CalendarCheckIcon, FileSpreadsheetIcon, ScaleIcon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS, Notice, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { addDays, dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { matchTerms } from '@erp/kit/termSearch';
import { countOf, formatCount, formatMoney, formatTime } from '@erp/kit/format';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { erpModulePath } from '@erp/erpPaths';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile } from '@erp/components/charts/StatParts';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { DayCashPanels } from '../components/DayCashPanels';
import { DayMixPanels } from '../components/DayMixPanels';
import { ShiftReportSheet } from '../components/ShiftReportSheet';
import { businessDay, isBalanced, wasCounted } from '../lib/endOfDay';
import { useRegisters } from '../lib/usePos';
import { CLOSED_SESSIONS_CAP, useEndOfDay } from '../lib/useEndOfDay';

/** End of day: one company day's closed tills, totals by tender, and every drawer's count. */
export default function EndOfDayPage() {
  const currency = useErpCurrency();
  const zone = useErpCompany()?.timezone;
  const registers = useRegisters();
  const [dayParam, setDay] = useQueryParam('day', '');
  const [registerId, setRegister] = useQueryParam('register', '');
  const today = businessDay(new Date(), zone);
  const day = isIsoDay(dayParam) ? dayParam : today;
  const [query, setQuery] = useQueryText('q');
  const { report, sessions, summary, sales, mix, mixCapped } = useEndOfDay({
    day,
    registerId,
    zone,
    currency,
  });
  const money = (n: number) => formatMoney(n, currency);
  const [onlyDifferences, setOnlyDifferences] = useScreenPref<boolean>('only-differences', false);
  const [zSession, setZSession] = useState<ErpRecord | null>(null);
  const differences = useMemo(
    () =>
      sessions.filter((s) => wasCounted(s) && !isBalanced(Number(s['variance']) || 0, currency)),
    [sessions, currency],
  );
  const shownSessions = useMemo(() => {
    const matches = matchTerms(query);
    return (onlyDifferences ? differences : sessions).filter((s) =>
      matches(
        String(s['session_number'] ?? ''),
        String(s['register_name'] ?? ''),
        String(s['cashier_name'] ?? ''),
      ),
    );
  }, [onlyDifferences, differences, sessions, query]);
  const hasCount = shownSessions.some(wasCounted);
  const shownTotals = useMemo(
    () =>
      shownSessions.reduce<{
        readonly sales: number;
        readonly expected: number;
        readonly counted: number;
        readonly variance: number;
      }>(
        (sum, s) => {
          const counted = wasCounted(s);
          return {
            sales: sum.sales + (Number(s['total_sales']) || 0),
            expected: sum.expected + (counted ? Number(s['expected_balance']) || 0 : 0),
            counted: sum.counted + (counted ? Number(s['closing_balance']) || 0 : 0),
            variance: sum.variance + (counted ? Number(s['variance']) || 0 : 0),
          };
        },
        { sales: 0, expected: 0, counted: 0, variance: 0 },
      ),
    [shownSessions],
  );
  const mixRead = sales.data !== undefined || (!sales.loading && sales.error === null);
  const mixPending = sales.error ? 'The day’s sales could not be read' : 'Reading the day’s sales';
  const varianceTone = isBalanced(summary.variance, currency)
    ? 'good'
    : summary.variance < 0
      ? 'bad'
      : 'warn';

  const columns: DataTableColumn<ErpRecord>[] = [
    { key: 'session_number', header: 'Session', render: (s) => String(s['session_number'] ?? '—') },
    { key: 'register_name', header: 'Register', render: (s) => String(s['register_name'] ?? '—') },
    { key: 'cashier_name', header: 'Cashier', render: (s) => String(s['cashier_name'] ?? '—') },
    {
      key: 'closed_at',
      header: 'Closed',
      render: (s) =>
        formatTime(s['closed_at']) ? (
          <Timestamp value={s['closed_at']} show="time" timeZone={zone} />
        ) : (
          '—'
        ),
    },
    {
      key: 'total_sales',
      header: 'Sales',
      align: 'right',
      render: (s) => money(Number(s['total_sales']) || 0),
    },
    {
      key: 'expected_balance',
      header: 'Expected',
      align: 'right',
      render: (s) => (wasCounted(s) ? money(Number(s['expected_balance']) || 0) : '—'),
    },
    {
      key: 'closing_balance',
      header: 'Counted',
      align: 'right',
      render: (s) => (wasCounted(s) ? money(Number(s['closing_balance']) || 0) : 'Not counted'),
    },
    {
      key: 'variance',
      header: 'Difference',
      align: 'right',
      render: (s) => {
        if (!wasCounted(s)) return <span className="text-ink3">—</span>;
        const v = Number(s['variance']) || 0;
        const tone = isBalanced(v, currency) ? 'text-ink3' : v < 0 ? 'text-bad' : 'text-warn';
        return <span className={cn('font-medium', tone)}>{money(v)}</span>;
      },
    },
    {
      key: '__zreport',
      header: 'Report',
      align: 'right',
      render: (s) => (
        <Btn
          size="xs"
          icon={<FileSpreadsheetIcon className="size-3" />}
          onClick={(e) => {
            e.stopPropagation();
            setZSession(s);
          }}
        >
          Z-Report
        </Btn>
      ),
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={CalendarCheckIcon}
      eyebrow="Point of sale"
      title="End of day"
      description={`The tills closed on one day${zone ? ` (${zone})` : ''}: takings by tender and every drawer’s expected and counted cash. The figures are the ones each close saved.`}
      actions={
        <>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pos.session.close', title: 'POS session close policy' }}
          >
            Close till policy
          </LogicFlowButton>
          <ReportCsvButton
            title={`Z report ${day}`}
            disabled={shownSessions.length === 0 || report.loading || Boolean(report.lastError)}
            header={[
              'Session',
              'Register',
              'Cashier',
              'Closed',
              'Sales',
              'Cash',
              'Card',
              'Mobile wallet',
              'Other ways to pay',
              'Expected',
              'Counted',
              'Difference',
            ]}
            rows={() =>
              shownSessions.map((s) => [
                String(s['session_number'] ?? ''),
                String(s['register_name'] ?? ''),
                String(s['cashier_name'] ?? ''),
                String(s['closed_at'] ?? ''),
                Number(s['total_sales']) || 0,
                Number(s['total_cash']) || 0,
                Number(s['total_card']) || 0,
                Number(s['total_mobile']) || 0,
                Number(s['total_other']) || 0,
                wasCounted(s) ? Number(s['expected_balance']) || 0 : null,
                wasCounted(s) ? Number(s['closing_balance']) || 0 : null,
                wasCounted(s) ? Number(s['variance']) || 0 : null,
              ])
            }
          />
          <ButtonLink variant="quiet" to={erpModulePath('pos', 'tills')}>
            Open tills
          </ButtonLink>
          <ButtonLink variant="quiet" to={erpModulePath('pos', 'reconciliation')}>
            Reconciliation
          </ButtonLink>
          <RefreshButton
            loading={report.loading || sales.loading}
            onClick={() => {
              report.reload();
              sales.reload();
            }}
            updatedAt={sessions.length > 0 ? [report.updatedAt, sales.updatedAt] : report.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Day and register"
          align="end"
          start={
            <>
              <PeriodStepper
                label={dayMediumLabel(day)}
                unit="day"
                onStep={(step) => setDay(addDays(day, step), { push: true })}
                onToday={() => setDay(null, { push: true })}
                shortcuts
              />
              <Field label="Day" dense className="w-44">
                <TextInput
                  type="date"
                  value={day}
                  onChange={(e) => {
                    if (isIsoDay(e.target.value)) setDay(e.target.value, { push: true });
                  }}
                />
              </Field>
              <Field label="Register" dense className="w-56">
                <select
                  className={INPUT_CLS}
                  value={registerId}
                  onChange={(e) => setRegister(e.target.value)}
                >
                  <option value="">All registers</option>
                  {(registers.data?.items ?? []).map((r) => (
                    <option key={String(r.id)} value={String(r.id)}>
                      {pickRecordLabel(r)}
                    </option>
                  ))}
                </select>
              </Field>
            </>
          }
        />

        {report.error && (
          <LoadFailed
            title="Could not load the day."
            error={report.error}
            onRetry={report.reload}
          />
        )}
        {report.data?.capped && (
          <Notice
            badge="Partial"
            badgeTone="warning"
            title={`More than ${formatCount(CLOSED_SESSIONS_CAP)} sessions closed that day`}
            description="Pick one register to see all of its tills."
          />
        )}
        {!report.data?.capped && mixCapped && (
          <Notice
            badge="Partial"
            badgeTone="warning"
            title="The sales mix covers only part of the day"
            description="Too many sales to read them all here. Pick one register for its full mix; the session totals above are complete."
          />
        )}

        {report.error && !report.data ? null : report.loading && !report.data ? (
          <KpiStripSkeleton essential count={8} />
        ) : (
          <KpiStrip
            label="Day figures"
            essential
            busy={report.loading || sales.loading}
            className="md:grid-cols-4 xl:grid-cols-8"
          >
            <StatTile
              label="Tills closed"
              value={formatCount(summary.sessions)}
              hint={countOf(summary.transactions, 'sale')}
            />
            <StatTile label="Gross sales" value={money(summary.grossSales)} />
            <StatTile
              label="Refunds"
              value={money(summary.refunds)}
              tone={summary.refunds > 0 ? 'warn' : 'neutral'}
            />
            <StatTile label="Net" value={money(summary.net)} hint="Sales less refunds" />
            <StatTile
              label="Cash difference"
              value={money(summary.variance)}
              tone={varianceTone}
              hint={`${formatCount(summary.short)} short · ${formatCount(summary.over)} over`}
            />
            <StatTile
              label="Not counted"
              value={formatCount(summary.uncounted)}
              tone={summary.uncounted > 0 ? 'warn' : 'neutral'}
              hint="Force-closed drawers"
            />
            <StatTile
              label="Average sale"
              value={mixRead ? money(mix.averageSale) : '—'}
              hint={
                mixRead
                  ? `${countOf(mix.sales, 'sale')}${mix.voided ? ` · ${formatCount(mix.voided)} voided` : ''}`
                  : mixPending
              }
              to={
                day === businessDay(new Date(), zone)
                  ? `${erpModulePath('pos', 'sales')}?period=today`
                  : undefined
              }
            />
            <StatTile
              label="Discounts given"
              value={mixRead ? money(mix.discounts) : '—'}
              tone={mixRead && mix.discounts > 0 ? 'warn' : 'neutral'}
              hint={mixRead ? `Tax collected ${money(mix.tax)}` : mixPending}
            />
          </KpiStrip>
        )}

        {report.error && !report.data ? null : (
          <ErpColumns cols={2}>
            <DayCashPanels
              summary={summary}
              money={money}
              varianceTone={varianceTone}
              waiting={report.loading && !report.data}
              resetKeys={[day, registerId]}
            />
            <DayMixPanels
              sales={sales}
              mix={mix}
              money={money}
              waiting={report.loading && !report.data}
              resetKeys={[day, registerId]}
            />
          </ErpColumns>
        )}

        <ErpSection
          id="tills-closed"
          title="Tills closed that day"
          icon={CalendarCheckIcon}
          count={report.data ? shownSessions.length : undefined}
          landmark
          resetKeys={[day, registerId, onlyDifferences, query]}
          actions={
            <>
              <SearchField
                label="Search closed tills"
                placeholder="Cashier, session or register"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-60 max-w-full"
                slashFocus
              />
              <ErpSwitch
                checked={onlyDifferences}
                onChange={setOnlyDifferences}
                label="Only cash differences"
              />
            </>
          }
        >
          <DataTable
            label="Tills closed that day"
            columns={columns}
            rows={shownSessions}
            rowKey={(s, i) => String(s.id ?? i)}
            loading={report.loading}
            failed={report.error !== null}
            footer={
              shownSessions.length > 1 ? (
                <tr>
                  <th scope="row" colSpan={4} className="text-start font-medium">
                    {countOf(shownSessions.length, 'till')}
                  </th>
                  <td className="erp-num">{money(shownTotals.sales)}</td>
                  <td className="erp-num">{hasCount ? money(shownTotals.expected) : '—'}</td>
                  <td className="erp-num">{hasCount ? money(shownTotals.counted) : '—'}</td>
                  <td className="erp-num">{hasCount ? money(shownTotals.variance) : '—'}</td>
                  <td />
                </tr>
              ) : undefined
            }
            empty={
              query.trim() && sessions.length > 0
                ? {
                    icon: <ScaleIcon />,
                    title: 'No matching tills',
                    action: (
                      <Btn variant="quiet" onClick={() => setQuery('')}>
                        Clear search
                      </Btn>
                    ),
                  }
                : onlyDifferences && sessions.length > 0
                  ? {
                      icon: <ScaleIcon />,
                      title: 'Every counted drawer balanced',
                      hint: 'No till closed short or over that day.',
                      action: (
                        <Btn size="xs" variant="quiet" onClick={() => setOnlyDifferences(false)}>
                          Show every till
                        </Btn>
                      ),
                    }
                  : {
                      icon: <CalendarCheckIcon />,
                      title: 'No till was closed that day',
                      hint: 'Pick another day, or close a till from Open tills.',
                    }
            }
          />
        </ErpSection>
      </ErpStack>
      {zSession && (
        <ShiftReportSheet
          session={zSession}
          mode="z"
          currency={currency}
          onClose={() => setZSession(null)}
        />
      )}
    </ErpPage>
  );
}

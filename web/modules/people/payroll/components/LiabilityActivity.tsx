import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { HandCoinsIcon, ReceiptTextIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { CollectedPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { loadFailureKind } from '../lib/failure';
import { firstDay } from '../lib/labels';
import { liabilityLabel, runAccrual } from '../lib/liabilities';
import { REMITTANCES_PATH, runDetailPath } from '../lib/paths';
import { num } from '../lib/values';
import { DayStamp } from './DayStamp';
import { SectionLoadFailed } from './SectionLoadFailed';

type Pages = ErpResource<CollectedPages<ErpRecord>>;

const LINE_CLASS = 'm-[var(--erp-panel-pad,0.75rem)]';

/**
 * The approved runs that added to the liabilities and the remittances that
 * paid them over, side by side, for the picked month or the whole year.
 */
export function LiabilityActivity({
  scopeLabel,
  monthPicked,
  onWholeYear,
  runs,
  scopedRuns,
  remittances,
  scopedRemits,
  remitFromTiles,
  money,
}: {
  /** "March 2026" or "2026". */
  readonly scopeLabel: string;
  readonly monthPicked: boolean;
  readonly onWholeYear: () => void;
  readonly runs: Pages;
  readonly scopedRuns: readonly ErpRecord[];
  readonly remittances: Pages;
  readonly scopedRemits: readonly ErpRecord[];
  /** Something is owed and the viewer may remit it from the tiles above. */
  readonly remitFromTiles: boolean;
  readonly money: (value: number) => string;
}) {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const matches = matchTerms(query);
  const visibleRemits = scopedRemits.filter((r) =>
    matches(liabilityLabel(String(r['liability'] ?? '')), String(r['reference'] ?? '')),
  );
  const runsFailure = loadFailureKind([runs]);
  const remitsFailure = loadFailureKind([remittances]);
  const runTotals = useMemo(() => {
    const totals = { tax: 0, withheld: 0, employer: 0, added: 0 };
    for (const r of scopedRuns) {
      totals.tax += num(r['total_tax']);
      totals.withheld += num(r['total_deductions']) + num(r['total_employer_benefits']);
      totals.employer += num(r['total_employer_contributions']);
      totals.added += runAccrual(r);
    }
    return totals;
  }, [scopedRuns]);
  const remitTotal = visibleRemits.reduce((sum, r) => sum + num(r['amount']), 0);
  const runColumns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'run',
      header: 'Run',
      render: (r) => (
        <span className="font-medium text-ink">{String(r['run_number'] ?? '') || 'Run'}</span>
      ),
    },
    {
      key: 'approved',
      header: 'Booked',
      render: (r) => <DayStamp day={firstDay(r['approved_at'], r['pay_date'])} />,
    },
    { key: 'tax', header: 'Tax', align: 'right', render: (r) => money(num(r['total_tax'])) },
    {
      key: 'withheld',
      header: 'Withheld + benefits',
      align: 'right',
      render: (r) => money(num(r['total_deductions']) + num(r['total_employer_benefits'])),
    },
    {
      key: 'employer',
      header: 'Employer contributions',
      align: 'right',
      render: (r) => money(num(r['total_employer_contributions'])),
    },
    {
      key: 'total',
      header: 'Added',
      align: 'right',
      render: (r) => <span className="font-semibold text-ink">{money(runAccrual(r))}</span>,
    },
  ];
  const remitColumns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'date',
      header: 'Paid on',
      render: (r) => <DayStamp day={firstDay(r['payment_date'])} />,
    },
    {
      key: 'liability',
      header: 'Liability',
      render: (r) => liabilityLabel(String(r['liability'] ?? '')),
    },
    { key: 'reference', header: 'Reference', render: (r) => String(r['reference'] ?? '') || '—' },
    { key: 'amount', header: 'Amount', align: 'right', render: (r) => money(num(r['amount'])) },
  ];

  return (
    <ErpColumns>
      <ErpSection
        id="runs-booked"
        title={`Runs booked · ${scopeLabel}`}
        icon={ReceiptTextIcon}
        landmark
        description="Approved runs and what each added to the liabilities."
        count={runs.data ? scopedRuns.length : undefined}
        resetKeys={[scopeLabel]}
        actions={
          monthPicked ? (
            <Btn size="xs" variant="quiet" onClick={onWholeYear}>
              Whole year
            </Btn>
          ) : undefined
        }
      >
        <SectionLoadFailed
          kind={runsFailure}
          quiet
          what="the approved runs"
          error={runs.error}
          onRetry={runs.reload}
          lineClassName={LINE_CLASS}
        />
        {runsFailure !== 'card' && (
          <DataTable
            label={`Approved runs, ${scopeLabel}`}
            columns={runColumns}
            rows={scopedRuns}
            rowKey={(r, i) => String(r.id ?? i)}
            loading={runs.loading && !runs.data}
            onRowActivate={(r) => {
              if (typeof r.id === 'string') void navigate(runDetailPath(r.id));
            }}
            empty={{
              icon: <ReceiptTextIcon />,
              title: 'No runs approved',
              hint: `Nothing was added to the liabilities in ${scopeLabel}.`,
            }}
            footer={
              <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                <th scope="row" colSpan={2} className="text-start font-semibold">
                  Total
                </th>
                <td className="erp-num">{money(runTotals.tax)}</td>
                <td className="erp-num">{money(runTotals.withheld)}</td>
                <td className="erp-num">{money(runTotals.employer)}</td>
                <td className="erp-num">{money(runTotals.added)}</td>
              </tr>
            }
          />
        )}
      </ErpSection>
      <ErpSection
        id="remittances"
        title={`Remittances · ${scopeLabel}`}
        icon={HandCoinsIcon}
        landmark
        description="Payments of the liabilities, each posted to the ledger."
        count={remittances.data ? scopedRemits.length : undefined}
        resetKeys={[scopeLabel]}
        actions={
          scopedRemits.length > 0 && (
            <SearchField
              label="Search remittances"
              placeholder="Reference or liability"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="w-48 max-w-full"
            />
          )
        }
      >
        <SectionLoadFailed
          kind={remitsFailure}
          quiet
          what="the remittances"
          error={remittances.error}
          onRetry={remittances.reload}
          lineClassName={LINE_CLASS}
        />
        {remitsFailure !== 'card' && (
          <DataTable
            label={`Remittances, ${scopeLabel}`}
            columns={remitColumns}
            rows={visibleRemits}
            rowKey={(r, i) => String(r.id ?? i)}
            loading={remittances.loading && !remittances.data}
            onRowActivate={(r) => {
              if (typeof r.id === 'string')
                void navigate(`${REMITTANCES_PATH}?record=${encodeURIComponent(r.id)}`);
            }}
            empty={
              scopedRemits.length
                ? noMatchesEmpty({ query, onClear: () => setQuery('') })
                : {
                    icon: <HandCoinsIcon />,
                    title: 'Nothing remitted',
                    hint: remitFromTiles
                      ? 'Remit an outstanding liability from its tile above.'
                      : `No payments in ${scopeLabel}.`,
                  }
            }
            footer={
              <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                <th scope="row" colSpan={3} className="text-start font-semibold">
                  {query.trim() ? 'Matching total' : 'Total'}
                </th>
                <td className="erp-num">{money(remitTotal)}</td>
              </tr>
            }
          />
        )}
      </ErpSection>
    </ErpColumns>
  );
}

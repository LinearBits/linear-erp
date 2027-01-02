import { lazy } from 'react';
import {
  Building2Icon,
  FileBarChartIcon,
  ScaleIcon,
  TrendingUpIcon,
  WavesIcon,
} from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const StatementsHubPage = lazy(() => import('./StatementsHubPage'));
const ProfitLossPage = lazy(() => import('./ProfitLossPage'));
const BalanceSheetPage = lazy(() => import('./BalanceSheetPage'));
const CashFlowPage = lazy(() => import('./CashFlowPage'));
const TrialBalancePage = lazy(() => import('./TrialBalancePage'));

/** Consolidated financial statements hub uniting overview, P&L, balance sheet, cash flow, and trial balance. */
export default function StatementsTabbedPage() {
  return (
    <ErpTabbedPage
      title="Financial statements"
      eyebrow="Finance"
      description="Posted-ledger statements: overview, P&L, balance sheet, cash flow, and trial balance."
      icon={FileBarChartIcon}
      tabsLabel="Financial statement views"
      tabs={[
        {
          id: 'overview',
          label: 'Overview',
          icon: FileBarChartIcon,
          permission: 'journalentry:view',
          render: () => <StatementsHubPage />,
        },
        {
          id: 'pnl',
          label: 'Profit & loss',
          icon: TrendingUpIcon,
          permission: 'journalentry:view',
          render: () => <ProfitLossPage />,
        },
        {
          id: 'balance-sheet',
          label: 'Balance sheet',
          icon: Building2Icon,
          permission: 'journalentry:view',
          render: () => <BalanceSheetPage />,
        },
        {
          id: 'cash-flow',
          label: 'Cash flow',
          icon: WavesIcon,
          permission: 'journalentry:view',
          render: () => <CashFlowPage />,
        },
        {
          id: 'trial-balance',
          label: 'Trial balance',
          icon: ScaleIcon,
          permission: 'journalentry:view',
          render: () => <TrialBalancePage />,
        },
      ]}
    />
  );
}

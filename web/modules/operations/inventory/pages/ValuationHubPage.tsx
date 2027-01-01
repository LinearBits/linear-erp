import { lazy } from 'react';
import { CalculatorIcon, TrendingUpIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const ValuationReportPage = lazy(() => import('./ValuationReportPage'));
const CogsReportPage = lazy(() => import('./CogsReportPage'));

/** Consolidated inventory valuation and cost-of-goods-sold reporting. */
export default function ValuationHubPage() {
  return (
    <ErpTabbedPage
      title="Valuation & COGS"
      eyebrow="Inventory"
      description="Inspect current stock valuation and cost of goods sold in one place."
      icon={CalculatorIcon}
      tabsLabel="Valuation views"
      tabs={[
        {
          id: 'valuation',
          label: 'Stock valuation',
          icon: CalculatorIcon,
          permission: 'inventory_reports:view',
          backendModules: ['reports'],
          render: () => <ValuationReportPage />,
        },
        {
          id: 'cogs',
          label: 'Cost of goods sold',
          icon: TrendingUpIcon,
          permission: 'inventory_reports:view',
          render: () => <CogsReportPage />,
        },
      ]}
    />
  );
}

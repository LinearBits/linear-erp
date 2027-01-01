import { lazy } from 'react';
import { Grid3x3Icon, WarehouseIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const WarehouseOverviewPage = lazy(() => import('./WarehouseOverviewPage'));
const StockMatrixPage = lazy(() => import('./StockMatrixPage'));

/** Consolidated warehouse overview and multi-warehouse stock matrix. */
export default function WarehousesHubPage() {
  return (
    <ErpTabbedPage
      title="Warehouses"
      eyebrow="Inventory"
      description="Compare warehouse health side by side or inspect stock across locations in a matrix."
      icon={WarehouseIcon}
      tabsLabel="Warehouse views"
      tabs={[
        {
          id: 'overview',
          label: 'At a glance',
          icon: WarehouseIcon,
          permission: 'stocklevel:view',
          render: () => <WarehouseOverviewPage />,
        },
        {
          id: 'matrix',
          label: 'Stock matrix',
          icon: Grid3x3Icon,
          permission: 'stocklevel:view',
          render: () => <StockMatrixPage />,
        },
      ]}
    />
  );
}

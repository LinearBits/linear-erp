import { lazy } from 'react';
import { PackageOpenIcon, PackagePlusIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const ReceiveOrderPage = lazy(() => import('./ReceiveOrderPage'));
const QuickReceivePage = lazy(() => import('./QuickReceivePage'));

/** Consolidated receiving workflow: against a purchase order or directly without one. */
export default function ReceivingHubPage() {
  return (
    <ErpTabbedPage
      title="Receiving"
      eyebrow="Inventory"
      description="Receive goods from an approved purchase order or book direct stock receipts."
      icon={PackageOpenIcon}
      tabsLabel="Receiving views"
      tabs={[
        {
          id: 'order',
          label: 'From order',
          icon: PackageOpenIcon,
          permission: 'purchaseorder:receive',
          backendModules: ['receiving'],
          render: () => <ReceiveOrderPage />,
        },
        {
          id: 'direct',
          label: 'Without order',
          icon: PackagePlusIcon,
          permission: 'stocklevel:edit',
          backendModules: ['receiving'],
          render: () => <QuickReceivePage />,
        },
      ]}
    />
  );
}

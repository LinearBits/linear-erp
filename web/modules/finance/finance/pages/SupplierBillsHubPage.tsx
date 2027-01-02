import { lazy } from 'react';
import { FileScanIcon, ScaleIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const BillMatchingPage = lazy(() => import('./BillMatchingPage'));
const ReadBillPage = lazy(() => import('./ReadBillPage'));

/** Consolidated supplier bill matching and bill entry workspace. */
export default function SupplierBillsHubPage() {
  return (
    <ErpTabbedPage
      title="Supplier bills"
      eyebrow="Finance"
      description="Match incoming bills to purchase orders and receipts, or scan and enter a new supplier bill."
      icon={ScaleIcon}
      tabsLabel="Supplier bill views"
      tabs={[
        {
          id: 'matching',
          label: 'Bill matching',
          icon: ScaleIcon,
          permission: 'invoice:view',
          render: () => <BillMatchingPage />,
        },
        {
          id: 'enter',
          label: 'Enter a bill',
          icon: FileScanIcon,
          permission: 'invoice:create',
          render: () => <ReadBillPage />,
        },
      ]}
    />
  );
}

import { lazy } from 'react';
import { BoxesIcon, CalendarClockIcon, FingerprintIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const BatchExpiryPage = lazy(() => import('./BatchExpiryPage'));
const BatchTracePage = lazy(() => import('./BatchTracePage'));
const SerialTracePage = lazy(() => import('./SerialTracePage'));

/** Consolidated inventory traceability workspace: expiry dates, batch trace, and serial trace. */
export default function TraceabilityHubPage() {
  return (
    <ErpTabbedPage
      title="Traceability"
      eyebrow="Inventory"
      description="Track expiring stock, trace batch movements, and follow serial numbers end to end."
      icon={BoxesIcon}
      tabsLabel="Traceability views"
      tabs={[
        {
          id: 'expiry',
          label: 'Expiry',
          icon: CalendarClockIcon,
          permission: 'batch:view',
          render: () => <BatchExpiryPage />,
        },
        {
          id: 'batches',
          label: 'Batch trace',
          icon: BoxesIcon,
          permission: 'batch:view',
          render: () => <BatchTracePage />,
        },
        {
          id: 'serials',
          label: 'Serial trace',
          icon: FingerprintIcon,
          permission: 'serialnumber:view',
          render: () => <SerialTracePage />,
        },
      ]}
    />
  );
}

import { lazy } from 'react';
import { CalendarClockIcon, SparklesIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const CustomerInsightsPage = lazy(() => import('./CustomerInsightsPage'));
const FollowUpsPage = lazy(() => import('./FollowUpsPage'));

/** Consolidated customer analytics insights and open follow-ups. */
export default function CustomerInsightsHubPage() {
  return (
    <ErpTabbedPage
      title="Insights & follow-ups"
      eyebrow="Customers"
      description="Analyze customer cohorts and lifetime value, and keep up with scheduled follow-ups."
      icon={SparklesIcon}
      tabsLabel="Customer insights views"
      tabs={[
        {
          id: 'insights',
          label: 'Customer insights',
          icon: SparklesIcon,
          permission: 'customers:view',
          render: () => <CustomerInsightsPage />,
        },
        {
          id: 'follow-ups',
          label: 'Follow-ups',
          icon: CalendarClockIcon,
          permission: 'customerenquiry:view',
          render: () => <FollowUpsPage />,
        },
      ]}
    />
  );
}

import { lazy } from 'react';
import { BellIcon, SlidersHorizontalIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const NotificationsPage = lazy(() => import('./NotificationsPage'));
const NotificationPreferencesPage = lazy(() => import('./NotificationPreferencesPage'));

/** Consolidated notifications inbox and delivery preferences. */
export default function NotificationsHubPage() {
  return (
    <ErpTabbedPage
      title="Notifications"
      eyebrow="Collaboration"
      description="Review workspace alerts and choose how you prefer to be notified."
      icon={BellIcon}
      tabsLabel="Notifications views"
      tabs={[
        {
          id: 'inbox',
          label: 'Inbox',
          icon: BellIcon,
          permission: 'notifications:view',
          render: () => <NotificationsPage />,
        },
        {
          id: 'preferences',
          label: 'Preferences',
          icon: SlidersHorizontalIcon,
          render: () => <NotificationPreferencesPage />,
        },
      ]}
    />
  );
}

import { lazy } from 'react';
import { KeySquareIcon, LockIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const SecurityPage = lazy(() => import('./SecurityPage'));
const SsoPage = lazy(() => import('./SsoPage'));

/** Consolidated security policies and single sign-on workspace. */
export default function SecurityHubPage() {
  return (
    <ErpTabbedPage
      title="Security & SSO"
      eyebrow="People and access"
      description="Workspace security policies and single sign-on configuration."
      icon={LockIcon}
      tabsLabel="Security views"
      tabs={[
        {
          id: 'policies',
          label: 'Policies',
          icon: LockIcon,
          permission: 'settings:configure',
          render: () => <SecurityPage />,
        },
        {
          id: 'sso',
          label: 'Single sign-on',
          icon: KeySquareIcon,
          permission: 'settings:configure',
          render: () => <SsoPage />,
        },
      ]}
    />
  );
}

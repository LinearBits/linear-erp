import { lazy } from 'react';
import { BookOpenIcon, ClipboardCheckIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const LogicCatalogPage = lazy(() => import('./LogicCatalogPage'));
const LogicChangesPage = lazy(() => import('./LogicChangesPage'));

/** Consolidated business rules catalog and pending rule change approvals. */
export default function LogicRulesHubPage() {
  return (
    <ErpTabbedPage
      title="Business rules"
      eyebrow="Workflows"
      description="Browse active decision tables and trees, and review proposed rule changes waiting for approval."
      icon={BookOpenIcon}
      tabsLabel="Business rules views"
      tabs={[
        {
          id: 'rules',
          label: 'Rules',
          icon: BookOpenIcon,
          permission: 'workflowlogic:view',
          render: () => <LogicCatalogPage />,
        },
        {
          id: 'changes',
          label: 'Changes to approve',
          icon: ClipboardCheckIcon,
          permission: 'workflowlogic:view',
          render: () => <LogicChangesPage />,
        },
      ]}
    />
  );
}

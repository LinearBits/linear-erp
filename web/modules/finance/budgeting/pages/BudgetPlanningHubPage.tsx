import { lazy } from 'react';
import { CalendarRangeIcon, TargetIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const BudgetPlannerPage = lazy(() => import('./BudgetPlannerPage'));
const BudgetVsActualPage = lazy(() => import('./BudgetVsActualPage'));

/** Consolidated budget planner and budget-vs-actual variance tracking. */
export default function BudgetPlanningHubPage() {
  return (
    <ErpTabbedPage
      title="Budget planner"
      eyebrow="Budgeting"
      description="Plan monthly allocations and compare actual ledger postings against approved budgets."
      icon={CalendarRangeIcon}
      tabsLabel="Budget planning views"
      tabs={[
        {
          id: 'planner',
          label: 'Planner',
          icon: CalendarRangeIcon,
          permission: 'budget:view',
          backendModules: ['budgeting'],
          render: () => <BudgetPlannerPage />,
        },
        {
          id: 'actuals',
          label: 'Budget vs actual',
          icon: TargetIcon,
          permission: 'budget:view',
          backendModules: ['budgeting'],
          render: () => <BudgetVsActualPage />,
        },
      ]}
    />
  );
}

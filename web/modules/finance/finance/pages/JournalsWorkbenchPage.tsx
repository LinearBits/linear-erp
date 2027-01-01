import { lazy } from 'react';
import { NotebookPenIcon, RepeatIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const JournalEntryPage = lazy(() => import('./JournalEntryPage'));
const RecurringJournalsPage = lazy(() => import('./RecurringJournalsPage'));

/** Consolidated manual journal entry and repeating journal schedules. */
export default function JournalsWorkbenchPage() {
  return (
    <ErpTabbedPage
      title="Journal entry"
      eyebrow="Finance"
      description="Post manual journal entries and manage recurring ledger schedules."
      icon={NotebookPenIcon}
      tabsLabel="Journal entry views"
      tabs={[
        {
          id: 'new',
          label: 'New entry',
          icon: NotebookPenIcon,
          permission: 'journalentry:view',
          render: () => <JournalEntryPage />,
        },
        {
          id: 'recurring',
          label: 'Repeating journals',
          icon: RepeatIcon,
          permission: 'journalentry:view',
          render: () => <RecurringJournalsPage />,
        },
      ]}
    />
  );
}

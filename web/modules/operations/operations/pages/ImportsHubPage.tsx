import { lazy } from 'react';
import { ListChecksIcon, UploadIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const ImportWizardPage = lazy(() => import('./ImportWizardPage'));
const ImportMonitorPage = lazy(() => import('./ImportMonitorPage'));

/** Consolidated bulk import wizard and live import monitor. */
export default function ImportsHubPage() {
  return (
    <ErpTabbedPage
      title="Imports"
      eyebrow="Operations"
      description="Upload spreadsheets step by step and monitor active or completed imports."
      icon={UploadIcon}
      tabsLabel="Import views"
      tabs={[
        {
          id: 'wizard',
          label: 'Wizard',
          icon: UploadIcon,
          permission: 'importhistory:view',
          render: () => <ImportWizardPage />,
        },
        {
          id: 'monitor',
          label: 'Monitor',
          icon: ListChecksIcon,
          permission: 'importhistory:view',
          render: () => <ImportMonitorPage />,
        },
      ]}
    />
  );
}

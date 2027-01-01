import { lazy } from 'react';
import { CalendarCheckIcon, FileSpreadsheetIcon, ReceiptTextIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const TaxCompliancePage = lazy(() => import('./TaxCompliancePage'));
const GenerateTaxReturnPage = lazy(() => import('./GenerateTaxReturnPage'));
const WithholdingTaxPage = lazy(() => import('./WithholdingTaxPage'));

/** Consolidated tax compliance, return generation, and withholding tax workspace. */
export default function TaxFilingHubPage() {
  return (
    <ErpTabbedPage
      title="Tax & compliance"
      eyebrow="Finance"
      description="Monitor filing deadlines, generate tax returns, and track withholding tax certificates."
      icon={CalendarCheckIcon}
      tabsLabel="Tax and compliance views"
      tabs={[
        {
          id: 'compliance',
          label: 'Compliance',
          icon: CalendarCheckIcon,
          permission: 'taxreport:view',
          render: () => <TaxCompliancePage />,
        },
        {
          id: 'generate',
          label: 'Generate return',
          icon: FileSpreadsheetIcon,
          permission: 'taxreport:create',
          render: () => <GenerateTaxReturnPage />,
        },
        {
          id: 'withholding',
          label: 'Withholding tax',
          icon: ReceiptTextIcon,
          permission: 'taxreport:view',
          render: () => <WithholdingTaxPage />,
        },
      ]}
    />
  );
}

import { lazy } from 'react';
import { ListChecksIcon, ShapesIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const AttributeTemplatesPage = lazy(() => import('./AttributeTemplatesPage'));
const AttributeValuesPage = lazy(() => import('./AttributeValuesPage'));

/** Consolidated attribute templates and allowed values workspace. */
export default function AttributeSetupHubPage() {
  return (
    <ErpTabbedPage
      title="Attribute setup"
      eyebrow="Catalog"
      description="Manage reusable attribute templates and the allowed values used to build variants."
      icon={ShapesIcon}
      tabsLabel="Attribute setup views"
      tabs={[
        {
          id: 'templates',
          label: 'Templates',
          icon: ShapesIcon,
          permission: 'productattribute:create',
          render: () => <AttributeTemplatesPage />,
        },
        {
          id: 'values',
          label: 'Values',
          icon: ListChecksIcon,
          permission: 'productattribute:view',
          render: () => <AttributeValuesPage />,
        },
      ]}
    />
  );
}

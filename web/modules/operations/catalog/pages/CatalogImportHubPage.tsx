import { lazy } from 'react';
import { PackageIcon, UploadIcon } from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const ProductImportPage = lazy(() => import('./ProductImportPage'));
const VariantImportPage = lazy(() => import('./VariantImportPage'));

/** Consolidated catalog importer for products and variants. */
export default function CatalogImportHubPage() {
  return (
    <ErpTabbedPage
      title="Import"
      eyebrow="Catalog"
      description="Bulk import products or product variants from CSV files."
      icon={UploadIcon}
      tabsLabel="Catalog import views"
      tabs={[
        {
          id: 'products',
          label: 'Products',
          icon: PackageIcon,
          permission: 'product:create',
          render: () => <ProductImportPage />,
        },
        {
          id: 'variants',
          label: 'Variants',
          icon: UploadIcon,
          permission: 'productvariant:create',
          render: () => <VariantImportPage />,
        },
      ]}
    />
  );
}

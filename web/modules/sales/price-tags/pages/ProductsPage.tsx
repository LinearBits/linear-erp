import { PackageIcon } from 'lucide-react';
import '../frame/base';
import { ProductsWorkspace } from '../components/products/ProductsWorkspace';
import { StudioFrame } from '../frame/StudioFrame';

export default function PriceTagProductsPage() {
  return (
    <StudioFrame
      page="products"
      icon={PackageIcon}
      description="The products your tags print: add, import, reprice and match photos, or pull them from the Catalog."
      scroll
    >
      {(banner) => <ProductsWorkspace banner={banner} />}
    </StudioFrame>
  );
}

import { HouseIcon } from 'lucide-react';
import { useQueryText } from '@erp/hooks/useQueryParam';
import '../frame/base';
import { DashboardPage } from '../dashboard/DashboardPage';
import { StudioFrame } from '../frame/StudioFrame';

export default function PriceTagDashboardPage() {
  const [query, setQuery] = useQueryText('q');
  return (
    <StudioFrame
      page="home"
      icon={HouseIcon}
      title="PriceTag Studio"
      description="Retail ads, price tags, shelf labels and promo signs, bound to your products and printed from this browser."
      scroll
    >
      {(banner) => <DashboardPage banner={banner} projectSearch={[query, setQuery]} />}
    </StudioFrame>
  );
}

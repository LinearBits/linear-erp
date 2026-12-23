import { LayoutTemplateIcon } from 'lucide-react';
import '../frame/base';
import { GalleryRoute } from '../gallery/GalleryRoute';

export default function PriceTagTemplatesPage() {
  return (
    <GalleryRoute
      mode="templates"
      icon={LayoutTemplateIcon}
      description="Grocery, fashion and Arabic campaign templates with editable pricing, ready for your products."
    />
  );
}

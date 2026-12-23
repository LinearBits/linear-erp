import { TagIcon } from 'lucide-react';
import '../frame/base';
import { GalleryRoute } from '../gallery/GalleryRoute';

export default function PriceTagLabelsPage() {
  return (
    <GalleryRoute
      mode="labels"
      icon={TagIcon}
      description="Print-ready labels for Brother, DYMO and thermal roll printers."
    />
  );
}

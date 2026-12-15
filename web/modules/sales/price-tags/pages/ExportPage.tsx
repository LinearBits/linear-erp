import { Printer } from 'lucide-react';
import '../frame/base';
import { PrintWorkspace } from '../components/export/PrintWorkspace';
import { StudioFrame } from '../frame/StudioFrame';

export default function PriceTagExportPage() {
  return (
    <StudioFrame
      page="export"
      icon={Printer}
      description="Lay designs out on label sheets and rolls, then print or export PDF, PNG, SVG and ZIP."
    >
      {(banner) => <PrintWorkspace banner={banner} />}
    </StudioFrame>
  );
}

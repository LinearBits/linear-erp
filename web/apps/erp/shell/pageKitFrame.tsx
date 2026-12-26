import { setDefaultPageKitHost, type PageFrameProps } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { erpPageKitHost } from '@erp/hooks/pageKitHost';

function ErpFrame(props: PageFrameProps) {
  return <ErpPage size="default" {...props} />;
}

/** Platform modules that draw `PageFrame` get the ERP's own page frame inside the ERP. */
setDefaultPageKitHost({ ...erpPageKitHost, Frame: ErpFrame });

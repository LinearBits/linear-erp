import { ReactFlowProvider } from '@xyflow/react';
import { BookOpenIcon } from 'lucide-react';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import UuidWorkspace from '../uuid/UuidWorkspace';
import type { ToolFrameProps } from '../shared/frame';
import { ToolLoading, ToolPage, useReactFlowCss } from '../shared/ToolPage';
import { DEV_TOOLS_MODULE_ID, TOOLS } from '../shared/tools';

function UuidFrame(props: ToolFrameProps) {
  return (
    <ToolPage
      meta={TOOLS.uuid}
      extra={
        <ButtonLink
          to={erpModulePath(DEV_TOOLS_MODULE_ID, TOOLS.uuidGuide.path)}
          icon={<BookOpenIcon aria-hidden="true" className="size-3.5" />}
        >
          Guide &amp; FAQ
        </ButtonLink>
      }
      {...props}
    />
  );
}

/** `/erp/dev-tools/uuid`: the UUID / GUID puzzle board. */
export default function UuidPage() {
  const ready = useReactFlowCss();
  if (!ready) return <ToolLoading meta={TOOLS.uuid} />;
  return (
    <ReactFlowProvider>
      <UuidWorkspace Frame={UuidFrame} />
    </ReactFlowProvider>
  );
}

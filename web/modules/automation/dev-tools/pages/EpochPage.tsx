import { ReactFlowProvider } from '@xyflow/react';
import TimeWorkspace from '../epoch/TimeWorkspace';
import type { ToolFrameProps } from '../shared/frame';
import { ToolLoading, ToolPage, useReactFlowCss } from '../shared/ToolPage';
import { TOOLS } from '../shared/tools';

function EpochFrame(props: ToolFrameProps) {
  return <ToolPage meta={TOOLS.epoch} {...props} />;
}

/** `/erp/dev-tools/epoch`: the epoch / timestamp board. */
export default function EpochPage() {
  const ready = useReactFlowCss();
  if (!ready) return <ToolLoading meta={TOOLS.epoch} />;
  return (
    <ReactFlowProvider>
      <TimeWorkspace Frame={EpochFrame} />
    </ReactFlowProvider>
  );
}

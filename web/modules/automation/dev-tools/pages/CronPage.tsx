import CronStudio from '../cron/CronStudio';
import type { ToolFrameProps } from '../shared/frame';
import { ToolPage } from '../shared/ToolPage';
import { TOOLS } from '../shared/tools';

function CronFrame(props: ToolFrameProps) {
  return <ToolPage meta={TOOLS.cron} {...props} />;
}

/** `/erp/dev-tools/cron`: the cron expression builder. */
export default function CronPage() {
  return <CronStudio Frame={CronFrame} />;
}

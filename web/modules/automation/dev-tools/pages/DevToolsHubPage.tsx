import { BookOpenIcon, WrenchIcon } from 'lucide-react';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { erpModulePath } from '@erp/erpPaths';
import { DEV_TOOLS_MODULE_ID, TOOLS, type ToolMeta } from '../shared/tools';

const OPEN = [TOOLS.cron, TOOLS.epoch, TOOLS.uuid] as const;
const REFERENCE = [TOOLS.uuidGuide] as const;

function ToolLinks({
  tools,
  label,
  fit = false,
}: {
  readonly tools: readonly ToolMeta[];
  readonly label: string;
  readonly fit?: boolean;
}) {
  return (
    <ErpGrid as="ul" min="15rem" label={label} fit={fit}>
      {tools.map((tool) => (
        <li key={tool.path} className="min-w-0">
          <HubLink
            to={erpModulePath(DEV_TOOLS_MODULE_ID, tool.path)}
            icon={tool.icon}
            title={tool.title}
            hint={tool.description}
          />
        </li>
      ))}
    </ErpGrid>
  );
}

/** `/erp/dev-tools`: a door to each developer tool. */
export default function DevToolsHubPage() {
  return (
    <ErpPage
      size="default"
      icon={WrenchIcon}
      title="Developer tools"
      description="Everyday utilities for schedules, timestamps, and identifiers. They run entirely in your browser."
    >
      <ErpStack>
        <ErpSection
          title="Tools"
          icon={WrenchIcon}
          count={OPEN.length}
          description="Saved schedules, bookmarks, countdowns, pins, and history stay in this browser."
          padded
          landmark
        >
          <ToolLinks tools={OPEN} label="Developer tools" fit />
        </ErpSection>
        <ErpSection title="Reference" icon={BookOpenIcon} count={REFERENCE.length} padded landmark>
          <ToolLinks tools={REFERENCE} label="Reference guides" />
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}

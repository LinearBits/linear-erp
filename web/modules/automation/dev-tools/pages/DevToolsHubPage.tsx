import { useQueryText, useQueryParam } from '@erp/hooks/useQueryParam';
import { BookOpenIcon, WrenchIcon } from 'lucide-react';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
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
  const [query, setQuery] = useQueryText('q');
  const [kind, setKind] = useQueryParam('kind', '', { allowed: ['tool', 'guide'] });
  const matches = matchTerms(query);
  const tools =
    kind === 'guide' ? [] : OPEN.filter((tool) => matches(tool.title, tool.description));
  const guides =
    kind === 'tool' ? [] : REFERENCE.filter((tool) => matches(tool.title, tool.description));
  return (
    <ErpPage
      size="default"
      icon={WrenchIcon}
      title="Developer tools"
      description="Build schedules, convert timestamps and work with identifiers in your browser."
    >
      <ErpStack>
        <SearchField
          value={query}
          onChange={setQuery}
          label="Search developer tools"
          placeholder="Search tools and guides"
        />
        <select
          aria-label="Resource type"
          value={kind}
          onChange={(e) =>
            setKind(e.target.value === 'tool' || e.target.value === 'guide' ? e.target.value : null)
          }
        >
          <option value="">Tools and guides</option>
          <option value="tool">Tools</option>
          <option value="guide">Guides</option>
        </select>
        {tools.length === 0 && guides.length === 0 && (
          <p role="status">No matching tools or guides</p>
        )}
        {tools.length > 0 && (
          <ErpSection
            title="Tools"
            icon={WrenchIcon}
            count={tools.length}
            description="Saved schedules, bookmarks, countdowns, pins and history can sync to your account."
            padded
            landmark
          >
            <ToolLinks tools={tools} label="Developer tools" fit />
          </ErpSection>
        )}
        {guides.length > 0 && (
          <ErpSection title="Reference" icon={BookOpenIcon} count={guides.length} padded landmark>
            <ToolLinks tools={guides} label="Reference guides" />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}

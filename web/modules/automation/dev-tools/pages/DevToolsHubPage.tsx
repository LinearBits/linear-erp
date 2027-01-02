import { ChevronDownIcon, BookOpenIcon, WrenchIcon } from 'lucide-react';
import { cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { useQueryText, useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { ErpColumns, ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { erpModulePath } from '@erp/erpPaths';
import { DEV_TOOLS_MODULE_ID, TOOLS, type ToolMeta } from '../shared/tools';

const OPEN = [TOOLS.cron, TOOLS.epoch, TOOLS.uuid] as const;
const REFERENCE = [TOOLS.uuidGuide] as const;

function ToolLinks({
  tools,
  label,
}: {
  readonly tools: readonly ToolMeta[];
  readonly label: string;
}) {
  return (
    <ErpGrid as="ul" min="20rem" label={label}>
      {tools.map((tool) => (
        <li key={tool.path} className="flex min-w-0 flex-col">
          <HubLink
            to={erpModulePath(DEV_TOOLS_MODULE_ID, tool.path)}
            icon={tool.icon}
            title={tool.title}
            hint={tool.description}
            hue={label === 'Developer tools' ? 'teal' : 'indigo'}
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
      size="large"
      icon={WrenchIcon}
      title="Developer tools"
      description="Build schedules, convert timestamps and work with identifiers in your browser."
    >
      <ErpStack>
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-0 flex-[1_1_16rem] sm:max-w-md">
            <SearchField
              id="dev-tools-search"
              name="dev-tools-search"
              value={query}
              onChange={setQuery}
              label="Search developer tools"
              placeholder="Search tools and guides"
            />
          </div>
          <div className="relative inline-flex max-w-full items-center">
            <select
              id="dev-tools-kind"
              name="kind"
              aria-label="Resource type"
              value={kind}
              onChange={(e) =>
                setKind(
                  e.target.value === 'tool' || e.target.value === 'guide' ? e.target.value : null,
                )
              }
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'h-9 appearance-none border border-border-control bg-field ps-3 pe-8 text-sm text-ink transition-colors hover:border-border-control-hover',
              )}
            >
              <option value="">Tools and guides</option>
              <option value="tool">Tools</option>
              <option value="guide">Guides</option>
            </select>
            <ChevronDownIcon
              aria-hidden="true"
              className="pointer-events-none absolute end-2.5 size-3.5 text-ink3"
            />
          </div>
        </div>
        {tools.length === 0 && guides.length === 0 ? (
          <p role="status">No matching tools or guides</p>
        ) : tools.length > 0 && guides.length > 0 ? (
          <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
            <ErpSection
              title="Tools"
              icon={WrenchIcon}
              count={tools.length}
              description="Saved schedules, bookmarks, countdowns, pins and history can sync to your account."
              padded
              landmark
            >
              <ToolLinks tools={tools} label="Developer tools" />
            </ErpSection>
            <ErpSection title="Reference" icon={BookOpenIcon} count={guides.length} padded landmark>
              <ToolLinks tools={guides} label="Reference guides" />
            </ErpSection>
          </ErpColumns>
        ) : (
          <>
            {tools.length > 0 && (
              <ErpSection
                title="Tools"
                icon={WrenchIcon}
                count={tools.length}
                description="Saved schedules, bookmarks, countdowns, pins and history can sync to your account."
                padded
                landmark
              >
                <ToolLinks tools={tools} label="Developer tools" />
              </ErpSection>
            )}
            {guides.length > 0 && (
              <ErpSection
                title="Reference"
                icon={BookOpenIcon}
                count={guides.length}
                padded
                landmark
              >
                <ToolLinks tools={guides} label="Reference guides" />
              </ErpSection>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}

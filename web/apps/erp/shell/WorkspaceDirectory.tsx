import { useRef, useState } from 'react';
import { LayoutGridIcon, ListIcon, PlusIcon, SearchIcon, XIcon } from 'lucide-react';
import {
  Btn,
  FilterPopover,
  SortDropdown,
  TextInput,
  ToggleGroup,
  ToggleGroupItem,
  cn,
  type SortDropdownOption,
} from '@linearbits/sdk/ui';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import { WorkspaceCard } from './WorkspaceCard';
import { WORD_BREAK, fold } from './navSearch';

type WorkspaceFilterKey = 'organization' | 'personal' | 'active';
type WorkspaceSortColumn = 'current' | 'name' | 'recent';

interface FilterOption {
  readonly id: WorkspaceFilterKey;
  readonly label: string;
}

const FILTER_OPTIONS: readonly FilterOption[] = [
  { id: 'organization', label: 'Organization' },
  { id: 'personal', label: 'Personal' },
  { id: 'active', label: 'Active session' },
];

const SORT_OPTIONS: readonly SortDropdownOption[] = [
  { value: 'current', label: 'active first' },
  { value: 'name', label: 'name' },
  { value: 'recent', label: 'last opened' },
];

function lastVisit(workspace: ErpWorkspaceSummary) {
  return Date.parse(workspace.lastLaunchedAt ?? '') || 0;
}

function parseSort(value: string): {
  readonly column: WorkspaceSortColumn;
  readonly desc: boolean;
} {
  const split = value.lastIndexOf('_');
  const rawColumn = split > 0 ? value.slice(0, split) : value;
  const column: WorkspaceSortColumn =
    rawColumn === 'name' || rawColumn === 'recent' ? rawColumn : 'current';
  return { column, desc: split > 0 && value.slice(split + 1) === 'desc' };
}

function matchesTypeFilter(
  workspace: ErpWorkspaceSummary,
  filters: readonly WorkspaceFilterKey[],
  activeTenantId: string | null,
): boolean {
  if (filters.length === 0) return true;
  const isPersonal = workspace.tenantType === 'personal';
  return filters.some((key) => {
    if (key === 'personal') return isPersonal;
    if (key === 'organization') return !isPersonal;
    return workspace.tenantId === activeTenantId;
  });
}

export function WorkspaceDirectory({
  workspaces,
  activeTenantId,
  activeCompanyId,
  baseDomain,
  canCreateWorkspace = false,
  onNewWorkspace,
  onOpen,
}: {
  readonly workspaces: readonly ErpWorkspaceSummary[];
  readonly activeTenantId: string | null;
  readonly activeCompanyId?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly canCreateWorkspace?: boolean | undefined;
  readonly onNewWorkspace?: (() => void) | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
}) {
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('current_asc');
  const [filters, setFilters] = useState<readonly WorkspaceFilterKey[]>([]);
  const [layout, setLayout] = useState<'cards' | 'list'>('cards');
  const { column: sortColumn, desc: sortDesc } = parseSort(sort);
  const words = fold(query).split(WORD_BREAK).filter(Boolean);
  const matches = (text: string) => words.every((word) => text.includes(word));
  const shown = workspaces
    .filter((workspace) => matchesTypeFilter(workspace, filters, activeTenantId))
    .flatMap((workspace) => {
      const label = fold([workspace.tenantName, workspace.tenantCode, workspace.host].join(' '));
      if (matches(label)) return [{ workspace, matchedCompanyId: undefined }];
      const companies = workspace.companies.filter((company) =>
        matches(
          fold([label, company.name, company.code, company.host, company.currency].join(' ')),
        ),
      );
      return companies.length
        ? [{ workspace, matchedCompanyId: companies.length === 1 ? companies[0]?.id : undefined }]
        : [];
    })
    .sort(({ workspace: a }, { workspace: b }) => {
      let cmp = 0;
      if (sortColumn === 'name') {
        cmp = a.tenantName.localeCompare(b.tenantName);
      } else if (sortColumn === 'recent') {
        cmp = lastVisit(b) - lastVisit(a);
      } else {
        cmp = Number(b.tenantId === activeTenantId) - Number(a.tenantId === activeTenantId);
      }
      return sortDesc ? -cmp : cmp;
    });
  const isFiltered = words.length > 0 || filters.length > 0;
  const clear = () => {
    setQuery('');
    searchRef.current?.focus();
  };

  return (
    <section className="erp-directory" aria-label="Linked workspaces">
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[9rem] flex-[1_1_11rem] sm:max-w-[14.5rem]">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-foreground-lighter"
          />
          <TextInput
            ref={searchRef}
            type="search"
            className="h-8 w-full border-border-control bg-field ps-8 pe-8 text-[12px] hover:border-border-control-hover"
            aria-label="Find a workspace or company"
            placeholder="Find a workspace…"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Escape' || !query) return;
              event.stopPropagation();
              event.preventDefault();
              clear();
            }}
          />
          {query ? (
            <button
              tabIndex={0}
              type="button"
              aria-label="Clear search"
              onClick={clear}
              className="absolute end-1.5 top-1/2 grid size-5 -translate-y-1/2 place-items-center rounded text-foreground-lighter hover:bg-surface-200 hover:text-foreground"
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          ) : null}
        </div>

        <FilterPopover
          name="Type"
          title="Filter workspaces by type"
          options={FILTER_OPTIONS}
          activeOptions={filters}
          valueKey="id"
          labelKey="label"
          onSaveFilters={(next) => setFilters(next)}
        />

        <SortDropdown
          label="Sort workspaces"
          labelPrefix="Sorted by"
          options={SORT_OPTIONS}
          value={sort}
          onChange={setSort}
        />

        <span
          role="status"
          className={isFiltered ? 'text-[12px] tabular-nums text-foreground-lighter' : 'sr-only'}
        >
          {isFiltered && <>{shown.length} of </>}
          {workspaces.length} {workspaces.length === 1 ? 'workspace' : 'workspaces'}
        </span>

        <div className="ms-auto flex min-w-0 shrink-0 items-center gap-2">
          <ToggleGroup
            type="single"
            size="sm"
            aria-label="Workspace layout"
            value={layout}
            onValueChange={(value) => setLayout(value === 'list' ? 'list' : 'cards')}
          >
            <ToggleGroupItem
              value="cards"
              aria-label="Cards"
              title="Cards"
              className="px-2"
              icon={<LayoutGridIcon />}
            />
            <ToggleGroupItem
              value="list"
              aria-label="List"
              title="List"
              className="px-2"
              icon={<ListIcon />}
            />
          </ToggleGroup>

          {canCreateWorkspace && onNewWorkspace ? (
            <Btn
              variant="primary"
              size="sm"
              className="shrink-0 whitespace-nowrap"
              icon={<PlusIcon className="size-3.5" />}
              onClick={onNewWorkspace}
            >
              New workspace
            </Btn>
          ) : null}
        </div>
      </div>

      <div
        className={cn(
          'grid',
          layout === 'list'
            ? 'erp-directory__list gap-2'
            : 'grid-cols-[repeat(auto-fill,minmax(min(100%,17.5rem),1fr))] gap-3.5',
        )}
      >
        {shown.map(({ workspace, matchedCompanyId }) => (
          <WorkspaceCard
            key={workspace.tenantId}
            workspace={workspace}
            active={workspace.tenantId === activeTenantId}
            activeCompanyId={activeCompanyId}
            matchedCompanyId={matchedCompanyId}
            baseDomain={baseDomain}
            layout={layout}
            onOpen={onOpen}
          />
        ))}
        {!shown.length && (
          <p className="col-span-full m-0 rounded-[var(--radius)] border border-dashed border-border-default bg-surface-75 px-4 py-8 text-center text-[14px] text-foreground-light">
            No workspaces or companies match.
          </p>
        )}
      </div>
    </section>
  );
}

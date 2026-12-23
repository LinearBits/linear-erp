import { useRef, useState } from 'react';
import { LayoutGridIcon, ListIcon, XIcon } from 'lucide-react';
import { Btn, INPUT_CLS, TextInput, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import { WorkspaceCard } from './WorkspaceCard';
import { WORD_BREAK, fold } from './navSearch';

function lastVisit(workspace: ErpWorkspaceSummary) {
  return Date.parse(workspace.lastLaunchedAt ?? '') || 0;
}

export function WorkspaceDirectory({
  workspaces,
  activeTenantId,
  activeCompanyId,
  baseDomain,
  onOpen,
}: {
  readonly workspaces: readonly ErpWorkspaceSummary[];
  readonly activeTenantId: string | null;
  readonly activeCompanyId?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
}) {
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('current');
  const [list, setList] = useState(false);
  const words = fold(query).split(WORD_BREAK).filter(Boolean);
  const matches = (text: string) => words.every((word) => text.includes(word));
  const shown = workspaces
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
      if (sort === 'name') return a.tenantName.localeCompare(b.tenantName);
      if (sort === 'recent') return lastVisit(b) - lastVisit(a);
      return Number(b.tenantId === activeTenantId) - Number(a.tenantId === activeTenantId);
    });
  const showSearch =
    workspaces.length > 1 ||
    workspaces.some((workspace) => workspace.companies.length > 1) ||
    !!query;
  const clear = () => {
    setQuery('');
    searchRef.current?.focus();
  };
  return (
    <section className="erp-directory" aria-label="Linked workspaces">
      {showSearch && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <div className="relative min-w-0 max-w-sm flex-[1_1_14rem]">
            <TextInput
              ref={searchRef}
              type="search"
              className="w-full border-border-control bg-field hover:border-border-control-hover"
              aria-label="Find a workspace or company"
              placeholder="Find a workspace or company"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== 'Escape' || !query) return;
                event.stopPropagation();
                event.preventDefault();
                clear();
              }}
            />
          </div>
          <span role="status" className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {words.length > 0 && <>{shown.length} of </>}
            {workspaces.length} {workspaces.length === 1 ? 'workspace' : 'workspaces'}
          </span>
          {query && (
            <Btn variant="ghost" icon={<XIcon className="size-3.5" />} onClick={clear}>
              Clear search
            </Btn>
          )}
          {workspaces.length > 1 && (
            <div className="ms-auto flex min-w-0 flex-wrap items-center gap-2">
              <select
                className={cn(
                  INPUT_CLS,
                  'erp-select erp-directory__sort max-w-full border-border-control bg-field hover:border-border-control-hover',
                )}
                value={sort}
                aria-label="Sort workspaces"
                onChange={(event) => setSort(event.target.value)}
              >
                <option value="current">Active first</option>
                <option value="name">Name (A–Z)</option>
                <option value="recent">Last opened</option>
              </select>
              <div
                role="group"
                aria-label="Workspace layout"
                className="inline-flex rounded-lg border border-border-default bg-surface-75 p-0.5"
              >
                {(
                  [
                    ['Cards', LayoutGridIcon, false],
                    ['List', ListIcon, true],
                  ] as const
                ).map(([label, Icon, value]) => (
                  <button
                    tabIndex={0}
                    key={label}
                    type="button"
                    title={label}
                    aria-label={label}
                    aria-pressed={list === value}
                    className={cn(
                      'inline-grid size-8 place-items-center rounded-md focus-visible:outline-2 focus-visible:outline-accent',
                      list === value
                        ? 'border border-border-default bg-surface-100 text-ink'
                        : 'text-ink3 hover:text-ink',
                    )}
                    onClick={() => setList(value)}
                  >
                    <Icon aria-hidden="true" className="size-4" />
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
      <div
        className={cn(
          'grid',
          list
            ? 'erp-directory__list gap-2'
            : 'grid-cols-[repeat(auto-fill,minmax(min(100%,19rem),1fr))] gap-3',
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
            onOpen={onOpen}
          />
        ))}
        {!shown.length && (
          <p
            className={cn(
              chromeText.sm,
              'col-span-full rounded-lg border border-dashed border-border-default bg-surface-75 px-4 py-8 text-center text-ink2',
            )}
          >
            No workspaces or companies match.
          </p>
        )}
      </div>
    </section>
  );
}

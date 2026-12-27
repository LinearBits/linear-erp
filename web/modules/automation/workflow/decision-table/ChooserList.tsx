import { useMemo, useState } from 'react';
import { ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';

export interface ChooserItem {
  readonly key: string;
  readonly label: string;
  /** What kind of thing it is, at the end of its line. */
  readonly hint?: string | undefined;
  readonly description?: string | undefined;
  /** Why it cannot be chosen again; it stays listed, so a search still finds it. */
  readonly taken?: string | undefined;
}

export interface ChooserGroup {
  readonly key: string;
  readonly label: string;
  readonly items: readonly ChooserItem[];
}

function matching(groups: readonly ChooserGroup[], query: string): readonly ChooserGroup[] {
  if (query.trim() === '') return groups;
  const matches = matchTerms(query);
  return groups
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => matches(group.label, item.label, item.hint ?? '')),
    }))
    .filter((group) => group.items.length > 0);
}

/** A long list of things to choose one from, grouped under headings, with a search over it. */
export function ChooserList({
  search,
  groups,
  onChoose,
}: {
  /** What the search looks for: "Find a field". */
  readonly search: string;
  readonly groups: readonly ChooserGroup[];
  readonly onChoose: (key: string) => void;
}) {
  const [query, setQuery] = useState('');
  const shown = useMemo(() => matching(groups, query), [groups, query]);
  return (
    <div className="space-y-4">
      <SearchField label={search} value={query} onChange={setQuery} onClear={() => setQuery('')} />
      {shown.length === 0 && query.trim() !== '' && (
        <NoMatches bare query={query.trim()} onClear={() => setQuery('')} />
      )}
      {shown.map((group) => (
        <section key={group.key} aria-label={group.label}>
          <h3 className={cn(chromeText.xs, 'm-0 mb-1 font-semibold text-ink2')}>{group.label}</h3>
          <ul className="m-0 grid list-none gap-0.5 p-0">
            {group.items.map((item) => (
              <li key={item.key}>
                <button
                  type="button"
                  tabIndex={0}
                  disabled={item.taken !== undefined}
                  onClick={() => onChoose(item.key)}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    'flex min-h-9 w-full items-center gap-2 px-2 py-1.5 text-start text-sm text-ink hover:bg-panel2 disabled:cursor-default disabled:text-ink3 disabled:hover:bg-transparent pointer-coarse:min-h-11',
                  )}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block wrap-anywhere">{item.label}</span>
                    {item.description && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {item.description}
                      </span>
                    )}
                  </span>
                  <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
                    {item.taken ?? item.hint}
                  </span>
                  {item.taken === undefined && (
                    <ChevronRightIcon
                      aria-hidden="true"
                      className="size-3.5 shrink-0 text-ink3 rtl:rotate-180"
                    />
                  )}
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

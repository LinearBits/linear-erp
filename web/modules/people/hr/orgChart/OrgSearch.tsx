import { useId, useState, type KeyboardEvent } from 'react';
import { Building2Icon, UserRoundIcon } from 'lucide-react';
import { chromeText, cn, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { SearchField } from '@erp/components/HubParts';
import { orgNodeLabel, type OrgNode } from '../lib/orgChart';

const MAX_RESULTS = 8;

/**
 * The chart's search box: typing dims everything that does not match, and the
 * list under it jumps to a match (arrows move through it, Enter takes the
 * highlighted one, Escape clears).
 */
export function OrgSearch({
  label,
  query,
  results,
  onQuery,
  onPick,
}: {
  readonly label: string;
  readonly query: string;
  readonly results: readonly OrgNode[];
  readonly onQuery: (query: string) => void;
  readonly onPick: (node: OrgNode) => void;
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const listId = useId();
  const shown = results.slice(0, MAX_RESULTS);
  const expanded = open && query.trim() !== '';
  const listed = expanded && shown.length > 0;
  const current = Math.max(0, Math.min(active, shown.length - 1));
  const optionId = (index: number) => `${listId}-option-${index}`;
  const pick = (node: OrgNode) => {
    onPick(node);
    setOpen(false);
  };
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (shown.length === 0) return;
      event.preventDefault();
      const step = event.key === 'ArrowDown' ? 1 : -1;
      setActive(listed ? (current + step + shown.length) % shown.length : 0);
      setOpen(true);
    } else if (event.key === 'Enter') {
      const node = (listed ? shown[current] : undefined) ?? results[0];
      if (!node) return;
      event.preventDefault();
      pick(node);
    } else if (event.key === 'Escape') {
      onQuery('');
      setOpen(false);
    }
  };
  return (
    <div
      className="relative w-full min-w-0 sm:w-72"
      onFocus={() => setOpen(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
      }}
    >
      <SearchField
        value={query}
        onChange={(value) => {
          onQuery(value);
          setActive(0);
          setOpen(true);
        }}
        label={label}
        slashFocus
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={listed}
        aria-controls={listed ? listId : undefined}
        aria-activedescendant={listed ? optionId(current) : undefined}
        onKeyDown={onKey}
      />
      {expanded && (
        <div
          className={cn(
            RADIUS_SHELL,
            'absolute inset-x-0 top-full z-20 mt-1 max-h-72 overflow-y-auto border border-edge bg-panel p-1 shadow-[var(--shadow-md)]',
          )}
        >
          {shown.length === 0 ? (
            <p role="status" className={cn(chromeText.xs, 'px-2 py-2 text-ink3')}>
              No one matches.
            </p>
          ) : (
            <ul id={listId} role="listbox" aria-label="Matches">
              {shown.map((node, index) => {
                const Icon = node.person ? UserRoundIcon : Building2Icon;
                const selected = index === current;
                return (
                  <li
                    key={node.id}
                    id={optionId(index)}
                    role="option"
                    aria-selected={selected}
                    onMouseDown={(event) => event.preventDefault()}
                    onMouseEnter={() => setActive(index)}
                    onClick={() => pick(node)}
                    className={cn(
                      RADIUS_CTRL,
                      'flex w-full min-w-0 cursor-pointer items-center gap-2 px-2 py-1.5 text-start',
                      selected && 'bg-panel2',
                    )}
                  >
                    <Icon aria-hidden="true" className="size-3.5 shrink-0 text-[var(--eh-ink)]" />
                    <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                      {orgNodeLabel(node)}
                    </span>
                    <span className={cn(chromeText.xs, 'shrink-0 truncate text-ink3')}>
                      {node.person?.title ?? ''}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
          {results.length > MAX_RESULTS && (
            <p className={cn(chromeText.xs, 'px-2 py-1 text-ink3')}>
              {`${formatCount(results.length - MAX_RESULTS)} more: keep typing to narrow it down.`}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

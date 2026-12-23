import { useRef, type KeyboardEvent, type RefObject } from 'react';
import { SearchIcon, XIcon } from 'lucide-react';
import { INPUT_CLS, cn, focusRing } from '@linearbits/sdk/ui';

export function useRailSearch(
  navRef: RefObject<HTMLElement | null>,
  query: string,
  setQuery: (value: string) => void,
) {
  const inputRef = useRef<HTMLInputElement>(null);
  const clear = () => {
    setQuery('');
    inputRef.current?.focus();
  };
  const onSearchKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (event.nativeEvent.isComposing || event.ctrlKey || event.altKey || event.metaKey || !query)
      return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      clear();
      return;
    }
    if (!query.trim() || !['ArrowDown', 'ArrowUp', 'Enter'].includes(event.key)) return;
    const entries = Array.from(
      navRef.current?.querySelectorAll<HTMLAnchorElement>('a[href]') ?? [],
    );
    const fromInput = event.target === inputRef.current;
    if (!entries.length) return;
    if (event.key === 'Enter') {
      if (fromInput && !event.shiftKey) {
        event.preventDefault();
        entries[0]?.click();
      }
      return;
    }
    const current = entries.findIndex((entry) => entry === event.target);
    if (!fromInput && current === -1) return;
    event.preventDefault();
    const index =
      event.key === 'ArrowDown' ? current + 1 : fromInput ? entries.length - 1 : current - 1;
    (entries[index] ?? inputRef.current)?.focus();
  };
  return {
    searchProps: { inputRef, query, setQuery, onSearchKeyDown, clear },
    onResultKeyDown: onSearchKeyDown,
  };
}

export function RailSearch({
  label,
  placeholder = label,
  inputRef,
  query,
  setQuery,
  onSearchKeyDown,
  clear,
}: ReturnType<typeof useRailSearch>['searchProps'] & { label: string; placeholder?: string }) {
  return (
    <div className="relative min-w-0 flex-1">
      <SearchIcon
        aria-hidden="true"
        className="erp-rail__search-icon pointer-events-none absolute top-1/2 size-3.5 -translate-y-1/2 text-ink3"
      />
      <input
        ref={inputRef}
        id="erp-rail-search"
        name="rail-search"
        type="search"
        aria-label={label}
        value={query}
        placeholder={placeholder}
        onChange={(event) => setQuery(event.target.value)}
        onKeyDown={onSearchKeyDown}
        className={cn(
          INPUT_CLS,
          'erp-rail__search w-full border-border-control bg-field ps-8 pe-8 hover:border-border-control-hover',
        )}
      />
      {query && (
        <button
          tabIndex={0}
          type="button"
          aria-label="Clear filter"
          onClick={clear}
          className={cn(
            focusRing,
            'erp-rail__clear absolute inset-y-0 end-0 grid w-8 place-items-center rounded text-ink3 hover:text-ink',
          )}
        >
          <XIcon aria-hidden="true" className="size-3.5" />
        </button>
      )}
    </div>
  );
}

import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { cn } from '@linearbits/sdk/ui';
import { SearchField as SearchInput } from '@erp/components/HubParts';
import { docsPaths } from '../lib/paths';

/** A search box that opens the search page; `/` focuses it. */
export function SearchField({ className }: { readonly className?: string | undefined }) {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void navigate(docsPaths.search(query.trim() || undefined));
  };
  return (
    <form role="search" onSubmit={submit} className={cn('min-w-0', className)}>
      <SearchInput
        id="erp-docs-search"
        name="docs-search"
        value={query}
        onChange={setQuery}
        label="Search the docs"
        slashFocus
      />
    </form>
  );
}

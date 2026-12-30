import { useState, type ReactNode } from 'react';
import { RefreshCwIcon } from 'lucide-react';
import { Btn, TextInput } from '@linearbits/sdk/ui';
import { matchTerms } from '@erp/kit/termSearch';
import type { ErpResource } from './api/useErpResource';
import { PlatformResults } from './PlatformResults';
import { ErpPanel, Segments } from './ui';

interface CollectionProps<T> {
  readonly title: string;
  readonly actions?: ReactNode;
  readonly label: string;
  readonly empty: string;
  readonly read: ErpResource<readonly T[]>;
  readonly rows?: readonly T[] | undefined;
  readonly terms: (item: T) => readonly (string | null | undefined)[];
  readonly filters?: readonly { label: string; matches: (item: T) => boolean }[];
  readonly children: (visible: readonly T[]) => ReactNode;
}

export function PlatformCollection<T>({
  title,
  actions,
  label,
  empty,
  read,
  rows = read.data,
  terms,
  filters,
  children,
}: CollectionProps<T>) {
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('All');
  const search = query.trim();
  const matchesSearch = matchTerms(search);
  const filter = filters?.find((option) => option.label === status);
  const matches = (rows ?? []).filter(
    (item) =>
      (!filter || filter.matches(item)) &&
      (!search || matchesSearch(...terms(item).map((value) => value ?? ''))),
  );
  const filtering = !!(filter || search);
  return (
    <ErpPanel
      title={title}
      actions={
        <div className="flex flex-wrap items-center gap-2">
          {filters && (
            <Segments
              label={`Filter ${label}`}
              value={status}
              onChange={setStatus}
              options={['All', ...filters.map((option) => option.label)].map((value) => ({
                label: value,
                value,
              }))}
            />
          )}
          <TextInput
            type="search"
            aria-label={`Search ${label}`}
            placeholder={`Search ${label}…`}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            className="max-w-60"
          />
          <Btn
            variant="quiet"
            size="xs"
            loading={read.loading}
            icon={<RefreshCwIcon className="size-3" />}
            onClick={read.reload}
          >
            Refresh
          </Btn>
          {actions}
        </div>
      }
    >
      <PlatformResults
        key={JSON.stringify([query, status])}
        read={read}
        rows={matches}
        label={label}
        empty={filtering ? `No matching ${label}` : empty}
        onClear={
          filtering
            ? () => {
                setStatus('All');
                setQuery('');
              }
            : undefined
        }
      >
        {children}
      </PlatformResults>
    </ErpPanel>
  );
}

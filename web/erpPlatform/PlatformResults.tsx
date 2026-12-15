import { useState, type ReactNode } from 'react';
import { Btn, EmptyState, Pager, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from './api/useErpResource';

const PAGE_SIZE = 25;
type Read = Pick<ErpResource<unknown>, 'loading' | 'data' | 'error' | 'reload'>;

export function PlatformReadNotice({ read, label }: { read: Read; label: string }) {
  if (read.error) {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3 p-3">
        <div role="alert" className="min-w-0 flex-1 basis-40 text-sm [overflow-wrap:anywhere]">
          <p className="font-medium text-ink">Could not load {label}</p>
          <p className="text-ink2">{read.error}</p>
        </div>
        <Btn size="sm" variant="quiet" loading={read.loading} onClick={read.reload}>
          Try again
        </Btn>
      </div>
    );
  }
  if (!read.loading || read.data !== undefined) return null;
  return (
    <div role="status" aria-label={`Loading ${label}`} className="space-y-2 p-3">
      <Skeleton className="h-7 w-full" />
      <Skeleton className="h-7 w-5/6" />
      <Skeleton className="h-7 w-2/3" />
    </div>
  );
}

export function PlatformResults<T>({
  rows,
  read,
  label,
  empty,
  onClear,
  children,
}: {
  rows: readonly T[];
  read: Read;
  label: string;
  empty: string;
  onClear?: (() => void) | undefined;
  children: (rows: readonly T[]) => ReactNode;
}) {
  const [page, setPage] = useState(0);
  const pageCount = Math.ceil(rows.length / PAGE_SIZE);
  const current = Math.max(0, Math.min(page, pageCount - 1));
  const start = current * PAGE_SIZE;
  if (!read.data && (read.error || read.loading))
    return <PlatformReadNotice read={read} label={label} />;
  return (
    <>
      <PlatformReadNotice read={read} label={label} />
      {!rows.length ? (
        <EmptyState
          title={empty}
          action={
            onClear ? (
              <Btn size="sm" variant="quiet" onClick={onClear}>
                Clear filters
              </Btn>
            ) : undefined
          }
        />
      ) : (
        <>
          {children(rows.slice(start, start + PAGE_SIZE))}
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2">
            <span role="status" className="text-xs text-ink3 tabular-nums">
              {pageCount > 1 ? `${start + 1}–${Math.min(start + PAGE_SIZE, rows.length)} of ` : ''}
              {rows.length.toLocaleString()} {rows.length === 1 ? 'result' : 'results'}
            </span>
            {pageCount > 1 && (
              <Pager
                page={current}
                pageCount={pageCount}
                onPageChange={setPage}
                label={`Pages of ${label}`}
              />
            )}
          </footer>
        </>
      )}
    </>
  );
}

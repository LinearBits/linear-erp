import { useEffect, useState, type ReactNode } from 'react';
import { Btn, EmptyState, Pager, Select, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from './api/useErpResource';

const PAGE_SIZES = [25, 50, 100].map((size) => ({
  value: String(size),
  label: `${size} per page`,
}));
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
  resetKey,
  onClear,
  children,
}: {
  rows: readonly T[];
  read: Read;
  label: string;
  empty: string;
  resetKey?: string | undefined;
  onClear?: (() => void) | undefined;
  children: (rows: readonly T[]) => ReactNode;
}) {
  const [page, setPage] = useState(0);
  const [size, setSize] = useState(25);
  useEffect(() => {
    setPage(0);
  }, [resetKey]);
  const pageCount = Math.ceil(rows.length / size);
  const current = Math.max(0, Math.min(page, pageCount - 1));
  if (page !== current) setPage(current);
  const start = current * size;
  if (!read.data && (read.error || read.loading))
    return <PlatformReadNotice read={read} label={label} />;
  return (
    <>
      <PlatformReadNotice read={read} label={label} />
      {!rows.length ? (
        <EmptyState
          layout="inline"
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
          {children(rows.slice(start, start + size))}
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2">
            <span role="status" dir="ltr" className="text-xs text-ink3 tabular-nums">
              {pageCount > 1 ? `${start + 1}–${Math.min(start + size, rows.length)} of ` : ''}
              {rows.length.toLocaleString()} {rows.length === 1 ? 'result' : 'results'}
            </span>
            {rows.length > 25 && (
              <div className="flex flex-wrap items-center gap-2">
                <Select
                  id={`platform-rows-per-page-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`}
                  name="rows-per-page"
                  aria-label={`Rows per page for ${label}`}
                  className="w-auto"
                  options={PAGE_SIZES}
                  value={String(size)}
                  onChange={(event) => {
                    const next = Number(event.target.value);
                    setSize(next);
                    setPage(Math.floor(start / next));
                  }}
                />
                {pageCount > 1 && (
                  <>
                    <Select
                      id={`platform-go-to-page-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`}
                      name="go-to-page"
                      aria-label={`Go to page of ${label}`}
                      className="w-auto"
                      options={Array.from({ length: pageCount }, (_, index) => ({
                        value: String(index),
                        label: `Page ${index + 1}`,
                      }))}
                      value={String(current)}
                      onChange={(event) => setPage(Number(event.target.value))}
                    />
                    <Pager
                      page={current}
                      pageCount={pageCount}
                      onPageChange={setPage}
                      label={`Pages of ${label}`}
                    />
                  </>
                )}
              </div>
            )}
          </footer>
        </>
      )}
    </>
  );
}

import { useEffect, useMemo, useState } from 'react';
import { Pager } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import type { Product } from '../../lib/types';

const PAGE_SIZE = 50;

export function useProductPages(
  sorted: readonly Product[],
  matchIds: ReadonlySet<string>,
  openId: string | null,
  search: string,
  sort: string,
) {
  const [page, setPage] = useState(0);
  const results = useMemo(
    () => sorted.filter((product) => matchIds.has(product.id)),
    [sorted, matchIds],
  );
  const pageCount = Math.ceil(results.length / PAGE_SIZE);
  const current = Math.max(0, Math.min(page, pageCount - 1));
  useEffect(() => {
    setPage(0);
  }, [search, sort]);
  const start = current * PAGE_SIZE;
  const matching = results.slice(start, start + PAGE_SIZE);
  const expanded =
    openId && !matching.some((product) => product.id === openId)
      ? sorted.find((product) => product.id === openId)
      : undefined;
  const visible = expanded ? [...matching, expanded] : matching;
  return { matching, visible, pageCount, current, setPage, start, results };
}

export function ProductPages({
  pages,
  selected,
  onChange,
  onSelectAll,
}: {
  pages: ReturnType<typeof useProductPages>;
  selected: ReadonlySet<string>;
  onChange: () => void;
  onSelectAll: (ids: string[]) => void;
}) {
  const { matching, current, setPage, pageCount, start, results } = pages;
  if (pageCount <= 1) return null;
  const canSelectAll =
    matching.every((row) => selected.has(row.id)) && results.some((row) => !selected.has(row.id));
  const jump = (next: number) => {
    setPage(next);
    onChange();
  };
  return (
    <div className="products-panel__pager" data-print="hide">
      <span role="status">
        {formatCount(start + 1)}–{formatCount(start + matching.length)} of{' '}
        {formatCount(results.length)}
      </span>
      <Pager page={current} pageCount={pageCount} onPageChange={jump} label="Product pages" />
      {canSelectAll && (
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={() => onSelectAll(results.map((row) => row.id))}
        >
          Select all {formatCount(results.length)} matching products
        </button>
      )}
    </div>
  );
}

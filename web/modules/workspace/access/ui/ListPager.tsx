import { Pager } from '@linearbits/sdk/ui';

/**
 * A paged list's pager: shown once there is more than one page, or while a
 * later page is open (a link or a removal can leave one past the end), and
 * left out of print. `page` is one-based, as the `page` query param reads.
 */
export function ListPager({
  page,
  total,
  size,
  label,
  onPageChange,
}: {
  readonly page: number;
  readonly total: number;
  readonly size: number;
  readonly label: string;
  readonly onPageChange: (page: number) => void;
}) {
  const pageCount = Math.max(page, Math.ceil(total / size));
  if (pageCount <= 1) return null;
  return (
    <Pager
      page={page - 1}
      pageCount={pageCount}
      onPageChange={(next) => onPageChange(next + 1)}
      label={label}
      data-print="hide"
    />
  );
}

import { INPUT_CLS } from '@linearbits/sdk/ui';

export function CardPageControls({
  order,
  filter,
  onOrder,
  onFilter,
}: {
  readonly order: string;
  readonly filter: string;
  readonly onOrder: (order: string) => void;
  readonly onFilter: (filter: string) => void;
}) {
  return (
    <>
      <select
        aria-label="Issue date order"
        className={INPUT_CLS}
        value={order === 'oldest' ? order : ''}
        onChange={(event) => onOrder(event.target.value)}
      >
        <option value="">Newest issued</option>
        <option value="oldest">Oldest issued</option>
      </select>
      <select
        aria-label="Filter this page"
        className={INPUT_CLS}
        value={filter}
        onChange={(event) => onFilter(event.target.value)}
      >
        <option value="">This page · All cards</option>
        <option value="funded">This page · With balance</option>
        <option value="expiring">This page · Expiring within 7 days</option>
        <option value="expired">This page · Expired with balance</option>
      </select>
    </>
  );
}

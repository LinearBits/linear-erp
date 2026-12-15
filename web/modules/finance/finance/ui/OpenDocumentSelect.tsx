import { useMemo } from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  readOpenItems,
  type OpenItem,
  type OpenItemSide,
  type OpenItemsResponse,
} from '../lib/aging';

/** What is still open on a document, in the document's own currency. */
export function openDocumentAmount(item: OpenItem): { amount: number; currency: string } {
  return { amount: item.foreign_amount || item.amount, currency: item.currency };
}

/**
 * The open invoices (or bills) of a side, of one party when `partyId` is set,
 * to pick the one a payment settles: each shown by number, party, what is
 * open on it, and when it falls due.
 */
export function OpenDocumentSelect({
  side,
  partyId,
  value,
  fallbackLabel,
  onChange,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  readonly side: OpenItemSide;
  readonly partyId: string;
  readonly value: string;
  /** The label of `value` when it is not among the open documents (still loading, or settled). */
  readonly fallbackLabel?: string | undefined;
  readonly onChange: (id: string, item: OpenItem | undefined) => void;
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
}) {
  const open = useErpResource<OpenItemsResponse>(`fn:getOpenItems:${side}`, (signal) =>
    callErpFunction<OpenItemsResponse>('getOpenItems', { side }, signal),
  );
  const documents = useMemo(
    () =>
      readOpenItems(open.data).filter(
        (item) =>
          item.kind === 'invoice' && item.amount > 0 && (!partyId || item.party_id === partyId),
      ),
    [open.data, partyId],
  );
  const noun = side === 'receivable' ? 'invoice' : 'bill';
  const listed = documents.some((item) => item.id === value);
  const empty = open.loading
    ? `Loading open ${noun}s…`
    : open.error && !open.data
      ? `Couldn't load open ${noun}s. Reopen this form to try again.`
      : documents.length === 0
        ? `No open ${noun}s${partyId ? ' for this party' : ''}`
        : `Choose an open ${noun} (optional)`;

  return (
    <select
      className={cn(INPUT_CLS, 'erp-select')}
      name="reference_id"
      value={value}
      aria-describedby={describedBy}
      aria-invalid={invalid}
      onChange={(e) =>
        onChange(
          e.target.value,
          documents.find((item) => item.id === e.target.value),
        )
      }
    >
      <option value="">{empty}</option>
      {value && !listed && <option value={value}>{fallbackLabel || `Selected ${noun}`}</option>}
      {documents.map((item) => {
        const { amount, currency } = openDocumentAmount(item);
        const due = dayMediumLabel(item.due_date.slice(0, 10));
        return (
          <option key={item.id} value={item.id}>
            {[
              item.number || `Unnumbered ${noun}`,
              partyId ? '' : item.party_name,
              `${formatMoney(amount, currency)} open`,
              due && !item.due_date.startsWith('0001') ? `due ${due}` : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </option>
        );
      })}
    </select>
  );
}

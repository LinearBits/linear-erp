import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import type { DataTableColumn } from '@erp/components/DataTable';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { cardCurrency, cardStatus, effectiveCardStatus, formatDay } from '../lib/giftCards';

/** The cards table: number, owner, balance against the first value, status, and (optionally) dates. */
export function cardColumns(
  currency: string | undefined,
  showDates: boolean,
): DataTableColumn<ErpRecord>[] {
  const money = (row: ErpRecord, key: string) =>
    formatMoney(Number(row[key]) || 0, cardCurrency(row, currency));
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'card_number',
      header: 'Card',
      render: (r) => <span className="font-mono text-ink">{String(r['card_number'] ?? '—')}</span>,
    },
    {
      key: 'customer_name',
      header: 'Customer',
      render: (r) => String(r['customer_name'] ?? '') || '—',
    },
    { key: 'balance', header: 'Balance', align: 'right', render: (r) => money(r, 'balance') },
    {
      key: 'initial_balance',
      header: 'Issued with',
      align: 'right',
      render: (r) => money(r, 'initial_balance'),
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={cardStatus(effectiveCardStatus(r))} />,
    },
  ];
  if (!showDates) return columns;
  return [
    ...columns,
    {
      key: 'issued_date',
      header: 'Issued',
      render: (r) => formatDay(r['issued_date'] ?? r['created_at']),
    },
    {
      key: 'expiry_date',
      header: 'Expires',
      render: (r) => (r['expiry_date'] ? formatDay(r['expiry_date']) : 'Never'),
    },
  ];
}

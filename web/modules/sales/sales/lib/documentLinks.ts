import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { documentPath, invoiceKind, text, type DocumentKind } from './documents';

/**
 * The documents around a sales document (quotation → order → invoice → credit
 * notes → returns): the reads that find them, where each opens, and its number.
 */

/** A read of documents linked to the open one. */
export type LinkQuery =
  | {
      readonly id: string;
      readonly label: string;
      readonly entity: 'Quotation' | 'SalesOrder' | 'Invoice' | 'Return';
      readonly byId: string;
    }
  | {
      readonly id: string;
      readonly label: string;
      readonly entity: 'Quotation' | 'SalesOrder' | 'Invoice' | 'Return';
      readonly filter: Readonly<Record<string, string>>;
    };

/**
 * The reads that find a document's neighbours, each on a column the server
 * filters by (`quotation_id`, `sales_order_id`, `credited_invoice_id`,
 * `sale_id`).
 */
export function linkQueries(kind: DocumentKind, record: ErpRecord): readonly LinkQuery[] {
  const id = typeof record.id === 'string' ? record.id : '';
  const out: LinkQuery[] = [];
  if (!id) return out;
  if (kind === 'quotation') {
    out.push({
      id: 'orders',
      label: 'Sales order',
      entity: 'SalesOrder',
      filter: { quotation_id: id },
    });
  }
  if (kind === 'order') {
    const quotation = text(record['quotation_id']);
    if (quotation)
      out.push({ id: 'quotation', label: 'Quotation', entity: 'Quotation', byId: quotation });
    out.push({
      id: 'invoices',
      label: 'Invoices',
      entity: 'Invoice',
      filter: { sales_order_id: id, invoice_type: 'sales' },
    });
  }
  if (kind === 'invoice') {
    const order = text(record['sales_order_id']);
    if (order) out.push({ id: 'order', label: 'Sales order', entity: 'SalesOrder', byId: order });
    out.push({
      id: 'credit-notes',
      label: 'Credit notes',
      entity: 'Invoice',
      filter: { credited_invoice_id: id, invoice_type: 'credit_note' },
    });
    const sale = text(record['sale_id']);
    if (sale)
      out.push({ id: 'returns', label: 'Returns', entity: 'Return', filter: { sale_id: sale } });
  }
  if (kind === 'credit-note') {
    const credited = text(record['credited_invoice_id']);
    if (credited)
      out.push({ id: 'invoice', label: 'Credits invoice', entity: 'Invoice', byId: credited });
  }
  return out;
}

/** Where a linked record opens: sales documents on their page, returns in their list. */
export function linkedRecordPath(entity: LinkQuery['entity'], record: ErpRecord): string {
  const id = typeof record.id === 'string' ? record.id : '';
  if (entity === 'Quotation') return documentPath('quotation', id);
  if (entity === 'SalesOrder') return documentPath('order', id);
  if (entity === 'Invoice') return documentPath(invoiceKind(record), id);
  return `${erpModulePath('returns', 'refunds')}?record=${encodeURIComponent(id)}`;
}

/** A linked record's number, for its link text. */
export function linkedRecordNumber(entity: LinkQuery['entity'], record: ErpRecord): string {
  const key =
    entity === 'Quotation'
      ? 'quotation_number'
      : entity === 'SalesOrder'
        ? 'order_number'
        : entity === 'Invoice'
          ? 'invoice_number'
          : 'return_number';
  return text(record[key]) || 'Draft';
}

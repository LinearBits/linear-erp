import { formatDate, formatTime } from '@erp/kit/format';
import type { EscPosReceiptData } from './hardware/receiptTemplate';
import { measuredUnit } from './measured';
import { taxIsIncluded, type SaleReceipt } from './receiptTypes';
import { receiptLines, saleTip } from './salesLedger';
import { parseOrderType } from './tableService';

/** What a receipt prints, from the booked sale or from what the till itself just rang up. */
export function buildStructuredThermalData(input: {
  readonly saleId: string;
  readonly saleRecord?: Record<string, unknown> | null;
  readonly receiptData?: SaleReceipt | undefined;
  readonly storeName: string;
  readonly taxId?: string | undefined;
  readonly address?: string | undefined;
  readonly phone?: string | undefined;
  readonly zone?: string | undefined;
  /** The sale's tenders, each on its own line (`receiptTendersFromPayments`). */
  readonly tenders?: readonly { readonly label: string; readonly amount: number }[] | undefined;
}): EscPosReceiptData {
  const { saleId, saleRecord, receiptData, storeName, taxId, address, phone, zone, tenders } =
    input;
  const nowIso = new Date().toISOString();
  const when = saleRecord?.['sale_date'] ?? saleRecord?.['created_at'] ?? nowIso;
  const dateStr = formatDate(when, { timeZone: zone }) || formatDate(nowIso, { timeZone: zone });
  const timeStr = formatTime(when, { timeZone: zone }) || formatTime(nowIso, { timeZone: zone });
  const store = {
    name: storeName,
    ...(address ? { address } : {}),
    ...(phone ? { phone } : {}),
    ...(taxId ? { taxId } : {}),
  };

  if (saleRecord) {
    const total = Number(saleRecord['total']) || 0;
    const tax = Number(saleRecord['tax']) || 0;
    const subtotal = Number(saleRecord['subtotal']) || total;
    const discount = Number(saleRecord['discount']) || 0;
    const taxIncluded = taxIsIncluded({ subtotal, discount, tax, total });
    const items = receiptLines(saleRecord['items'], taxIncluded).map((l) => ({
      name: l.name,
      quantity: l.quantity,
      unit: l.unit,
      unitPrice: l.unitPrice,
      total: l.amount,
      serviceCharge: l.serviceCharge,
    }));
    const change = Number(saleRecord['change_given']) || 0;
    const tip = saleTip(saleRecord);
    const received = Number(saleRecord['amount_received']) || total;
    const method = String(saleRecord['payment_method'] ?? 'cash');
    const docNum =
      String(saleRecord['invoice_number'] ?? '').trim() ||
      String(saleRecord['sale_number'] ?? '').trim() ||
      saleId.slice(0, 8);
    return {
      store,
      receipt: {
        number: docNum,
        date: dateStr,
        time: timeStr,
        timestampIso: typeof when === 'string' ? when : nowIso,
        cashier: String(saleRecord['cashier_name'] ?? '').trim() || undefined,
        customer: String(saleRecord['customer_name'] ?? '').trim() || undefined,
        orderType: parseOrderType(saleRecord['order_type']),
      },
      items,
      totals: {
        subtotal,
        ...(discount > 0 ? { discount } : {}),
        tax,
        taxIncluded,
        ...(tip > 0 ? { tip } : {}),
        total,
      },
      payments:
        tenders && tenders.length > 0
          ? tenders.map((t) => ({ method: t.label, amount: t.amount }))
          : [{ method, amount: received }],
      ...(change > 0 ? { change } : {}),
      barcode: docNum,
    };
  }

  if (receiptData) {
    const docNum = receiptData.invoiceNumber || saleId.slice(0, 8);
    return {
      store,
      receipt: {
        number: docNum,
        date: dateStr,
        time: timeStr,
        timestampIso: nowIso,
        customer: receiptData.customer,
        orderType: receiptData.orderType,
      },
      items: receiptData.lines.map((l) => ({
        name: l.name,
        quantity: l.quantity,
        unit: measuredUnit(l.unit)?.id,
        unitPrice: l.quantity > 0 ? l.amount / l.quantity : l.amount,
        total: l.amount,
        serviceCharge: l.serviceCharge,
      })),
      totals: {
        subtotal: receiptData.subtotal,
        ...(receiptData.discount > 0 ? { discount: receiptData.discount } : {}),
        tax: receiptData.tax,
        taxIncluded: taxIsIncluded(receiptData),
        ...(receiptData.tip && receiptData.tip > 0 ? { tip: receiptData.tip } : {}),
        total: receiptData.total,
      },
      payments: receiptData.tenders.map((t) => ({ method: t.label, amount: t.amount })),
      ...(receiptData.change > 0 ? { change: receiptData.change } : {}),
      barcode: docNum,
    };
  }

  return {
    store,
    receipt: { number: saleId.slice(0, 8), date: dateStr, time: timeStr, timestampIso: nowIso },
    items: [],
    totals: { subtotal: 0, tax: 0, total: 0 },
    payments: [],
    barcode: saleId.slice(0, 8),
  };
}

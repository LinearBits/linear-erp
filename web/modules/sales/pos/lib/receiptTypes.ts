/** A booked sale as the till shows it once payment completes. */
export interface SaleReceipt {
  readonly saleId: string;
  readonly invoiceNumber: string;
  readonly subtotal: number;
  readonly discount: number;
  readonly tax: number;
  readonly tip?: number | undefined;
  readonly total: number;
  readonly tenders: readonly { readonly label: string; readonly amount: number }[];
  readonly change: number;
  readonly lines: readonly {
    readonly name: string;
    readonly quantity: number;
    readonly amount: number;
  }[];
  readonly customer: string;
  readonly warnings: readonly string[];
}

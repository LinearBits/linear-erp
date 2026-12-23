import { erpModulePath } from '@erp/erpPaths';

/** A stock transfer to start from another page: the form opens with it filled in. */
export interface TransferDraft {
  readonly from: string;
  readonly to: string;
  readonly items: readonly {
    readonly productId: string;
    readonly variantId: string;
    readonly quantity: number;
  }[];
}

/** Lines past this are left for a second transfer: the address has to stay short enough. */
export const TRANSFER_LINK_LINES = 40;

export function transferLink({ from, to, items }: TransferDraft): string {
  const query = new URLSearchParams({ from, to });
  for (const item of items.slice(0, TRANSFER_LINK_LINES))
    query.append('item', [item.productId, item.variantId, item.quantity].join('|'));
  return `${erpModulePath('inventory', 'new-transfer')}?${query.toString()}`;
}

/** The transfer an address asks for, or null when it names none. */
export function readTransferLink(query: URLSearchParams): TransferDraft | null {
  const from = query.get('from');
  const to = query.get('to');
  if (!from || !to || from === to) return null;
  const items = query
    .getAll('item')
    .slice(0, TRANSFER_LINK_LINES)
    .map((value) => {
      const [productId = '', variantId = '', quantity = ''] = value.split('|');
      return { productId, variantId, quantity: Number(quantity) };
    })
    .filter((item) => item.productId && Number.isFinite(item.quantity) && item.quantity > 0);
  return { from, to, items };
}

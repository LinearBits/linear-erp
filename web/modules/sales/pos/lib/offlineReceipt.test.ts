import { describe, expect, it } from 'vitest';
import { offlineReceiptHtml } from './offlineReceipt';
import { buildStructuredThermalData } from './thermalReceipt';

describe('the receipt of a sale taken with no connection', () => {
  it('prints the shop, the lines, the total and the temporary number, with names escaped', () => {
    const html = offlineReceiptHtml(
      buildStructuredThermalData({
        saleId: 'OFF-REG1-0001-ABCD',
        storeName: 'Nour <Market>',
        taxId: '123',
        receiptData: {
          saleId: '',
          invoiceNumber: 'OFF-REG1-0001-ABCD',
          subtotal: 57,
          discount: 0,
          tax: 7,
          total: 57,
          tenders: [{ label: 'Cash', amount: 60 }],
          change: 3,
          lines: [{ name: 'شاي', quantity: 1, amount: 57 }],
          customer: 'Walk-in customer',
          warnings: [],
        },
      }),
      (n) => `E£${n.toFixed(2)}`,
    );
    for (const said of [
      'Nour &#60;Market&#62;',
      'Tax no. 123',
      '1 × شاي',
      'OFF-REG1-0001-ABCD',
      'E£57.00',
      'E£3.00',
      'Taken offline',
    ])
      expect(html).toContain(said);
    expect(html).not.toContain('<Market>');
  });
});

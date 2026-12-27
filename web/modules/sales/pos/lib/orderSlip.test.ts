// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { printHtml } from '@erp/components/printFrame';
import { companyDetails } from './offlineReceipt';
import { printOrderSlip, type OrderSlip } from './orderSlip';

vi.mock('@erp/components/printFrame', () => ({ printHtml: vi.fn(() => true) }));
vi.mock('./offlineReceipt', () => ({ companyDetails: vi.fn() }));

const slip: OrderSlip = {
  title: 'Payment received',
  number: 'SO-1',
  customer: '',
  goods: [],
  money: [],
  note: '',
};
const print = () => printOrderSlip(slip, { id: 'c1', name: 'Nour Market' }, { id: 's1' });

describe('printOrderSlip', () => {
  beforeEach(() => vi.mocked(printHtml).mockClear());

  it('prints nothing when the shop details could not be read', async () => {
    vi.mocked(companyDetails).mockRejectedValue(new ErpApiError('Server down', 503));
    await expect(print()).rejects.toThrow('Server down');
    expect(printHtml).not.toHaveBeenCalled();
  });

  it('prints the shop name alone for a role that may not read the details', async () => {
    vi.mocked(companyDetails).mockRejectedValue(new ErpApiError('No', 403));
    await print();
    expect(vi.mocked(printHtml).mock.calls[0]?.[0]).toContain('Nour Market');
  });
});

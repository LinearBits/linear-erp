/**
 * @vitest-environment happy-dom
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DownloadPdfButton } from './DownloadPdfButton';

const callErpFunction = vi.hoisted(() => vi.fn());
const saveBlob = vi.hoisted(() => vi.fn());
const push = vi.hoisted(() => vi.fn());

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  callErpFunction,
}));
vi.mock('@erp-platform/api/attachments', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  saveBlob,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useToast: () => ({ push }),
}));

const FILE = {
  file_name: 'Invoice INV-7.pdf',
  content_type: 'application/pdf',
  content: btoa('%PDF-1.7 \u00e2'),
};

describe('DownloadPdfButton', () => {
  beforeEach(() => vi.clearAllMocks());

  it('saves the bytes the server drew under their own name', async () => {
    callErpFunction.mockResolvedValue(FILE);
    render(<DownloadPdfButton document="invoice" id="i1" />);
    fireEvent.click(screen.getByRole('button', { name: 'Download PDF' }));
    await waitFor(() => expect(saveBlob).toHaveBeenCalledTimes(1));
    expect(callErpFunction).toHaveBeenCalledWith('getSalesDocumentPdf', {
      document: 'invoice',
      id: 'i1',
    });
    const [blob, name] = saveBlob.mock.calls[0] as [Blob, string];
    expect(name).toBe('Invoice INV-7.pdf');
    expect(blob.type).toBe('application/pdf');
    expect(blob.size).toBe(10);
  });

  it('asks purchasing for a purchase order', async () => {
    callErpFunction.mockResolvedValue(FILE);
    render(<DownloadPdfButton document="purchase_order" id="p1" />);
    fireEvent.click(screen.getByRole('button'));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('getPurchaseOrderPdf', {
        purchase_order_id: 'p1',
      }),
    );
  });

  it('says why nothing was saved', async () => {
    callErpFunction.mockRejectedValue(new Error('Your role does not show everything'));
    render(<DownloadPdfButton document="invoice" id="i1" />);
    await act(async () => fireEvent.click(screen.getByRole('button')));
    expect(push).toHaveBeenCalledWith(expect.any(String), 'error');
    expect(saveBlob).not.toHaveBeenCalled();
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { previewReceipt, printReceipt } from '../lib/posApi';
import { PrintedReceipt } from './PrintedReceipt';

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return { ...real, previewReceipt: vi.fn(), printReceipt: vi.fn() };
});

const HTML = '<html><body><p>Receipt POS-1</p></body></html>';

describe('PrintedReceipt', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(previewReceipt).mockReset();
    vi.mocked(printReceipt).mockReset();
  });

  it('opens the print dialog for an original that reads the same as the preview', async () => {
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt).mockResolvedValue({ html: HTML, kind: 'original', copyNumber: 0 });
    render(<PrintedReceipt saleId="sale-1" />);

    const frame = await screen.findByTitle('Printed receipt');
    const print = vi.fn();
    Object.defineProperty(frame, 'contentWindow', { configurable: true, value: { print } });
    fireEvent.click(screen.getByRole('button', { name: 'Print' }));

    await waitFor(() => expect(screen.getByText('Printed original')).toBeTruthy());
    expect(printReceipt).toHaveBeenCalledTimes(1);
    expect(print).toHaveBeenCalledTimes(1);
  });
});

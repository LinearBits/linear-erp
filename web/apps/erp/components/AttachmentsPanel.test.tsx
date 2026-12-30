/**
 * @vitest-environment happy-dom
 */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSession } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { AttachmentsPanel } from './AttachmentsPanel';

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const receipt = {
  id: 'f-1',
  kind: 'receipt',
  file_name: 'taxi.pdf',
  content_type: 'application/pdf',
  size_bytes: 2048,
  uploaded_by: 'Mona Ali',
  created_at: '2026-12-20T10:00:00Z',
};
const files = (over: Record<string, unknown> = {}) => ({
  items: [receipt],
  can_add: true,
  can_remove: true,
  max_bytes: 20 * 1024 * 1024,
  max_files: 50,
  ...over,
});

function answer(body: unknown, status = 200) {
  return new Response(JSON.stringify(status < 400 ? { data: body } : { error: body }), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

/** Routes each request by path; the list answers what `list` returns at the time. */
function server(list: () => Response, other: (url: string, init?: RequestInit) => Response) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
    const url = String(input);
    return Promise.resolve(url.includes('listAttachments') ? list() : other(url, init));
  });
}

const show = (props: Partial<Parameters<typeof AttachmentsPanel>[0]> = {}) =>
  render(<AttachmentsPanel entity="Expense" recordId="e-1" {...props} />);

describe('AttachmentsPanel', () => {
  beforeEach(() => connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1'));
  afterEach(() => {
    resetErpSession();
    resetErpResourcesForTests();
    vi.restoreAllMocks();
  });

  it('lists the files and adds one to the record', async () => {
    let list = files({ items: [] });
    const sent: { url: string; init?: RequestInit | undefined }[] = [];
    server(
      () => answer(list),
      (url, init) => {
        sent.push({ url, init });
        list = files();
        return answer(receipt);
      },
    );
    show({ kind: 'receipt', addLabel: 'Add receipt' });
    expect(await screen.findByText('No files are kept with this record yet.')).toBeTruthy();
    const file = new File(['%PDF'], 'taxi.pdf', { type: 'application/pdf' });
    await act(async () => {
      fireEvent.change(screen.getByLabelText('Add receipt', { selector: 'input' }), {
        target: { files: [file] },
      });
    });
    const row = await screen.findByRole('listitem');
    expect(within(row).getByText('taxi.pdf')).toBeTruthy();
    expect(within(row).getByText(/2 KB · .* · Mona Ali/)).toBeTruthy();
    expect(sent[0]?.url).toContain('/api/v1/attachments/Expense/e-1/files?kind=receipt&upload_id=');
    expect((sent[0]?.init?.body as FormData).get('file')).toBeInstanceOf(File);
  });

  it('drops files and retries only the failed upload with its original id', async () => {
    const urls: string[] = [];
    server(
      () => answer(files()),
      (url) => {
        urls.push(url);
        return urls.length === 2 ? answer({ message: 'Busy' }, 503) : answer(receipt);
      },
    );
    show();
    const panel = await screen.findByRole('region', { name: /Files/ });
    await screen.findByText('taxi.pdf');
    const list = [new File(['a'], 'a.pdf'), new File(['b'], 'b.pdf')];
    fireEvent.drop(panel, { dataTransfer: { files: list } });
    fireEvent.click(await screen.findByRole('button', { name: 'Retry failed uploads (1)' }));
    await waitFor(() => expect(screen.queryByText(/Retry failed uploads/)).toBeNull());
    expect(urls).toHaveLength(3);
    expect(urls[0]).not.toBe(urls[1]);
    expect(urls[2]).toBe(urls[1]);
  });

  it('searches filenames and uploaders and ignores drops on read-only records', async () => {
    const other = vi.fn(() => answer(receipt));
    server(
      () =>
        answer(
          files({
            can_add: false,
            items: [receipt, { ...receipt, id: 'f-2', file_name: 'bill.pdf', uploaded_by: 'Sam' }],
          }),
        ),
      other,
    );
    show();
    const search = await screen.findByRole('searchbox', { name: 'Find files' });
    fireEvent.change(search, { target: { value: 'mona taxi' } });
    expect(screen.queryByText('bill.pdf')).toBeNull();
    expect(screen.getByText('taxi.pdf')).toBeTruthy();
    fireEvent.drop(screen.getByRole('region', { name: /Files/ }), {
      dataTransfer: { files: [new File(['a'], 'a.pdf')] },
    });
    expect(other).not.toHaveBeenCalled();
  });

  it('says what went wrong with a file that is too large and does not send it', async () => {
    const other = vi.fn(() => answer(receipt));
    server(() => answer(files({ items: [], max_bytes: 3 })), other);
    show();
    await screen.findByText('No files are kept with this record yet.');
    fireEvent.change(screen.getByLabelText('Add file', { selector: 'input' }), {
      target: { files: [new File(['12345'], 'big.pdf')] },
    });
    expect((await screen.findByRole('alert')).textContent).toContain(
      'big.pdf: a file can be up to 3 B.',
    );
    expect(other).not.toHaveBeenCalled();
  });

  it('removes a file only with a reason', async () => {
    let list = files();
    const bodies: unknown[] = [];
    server(
      () => answer(list),
      (_url, init) => {
        bodies.push(JSON.parse(String(init?.body)));
        list = files({ items: [] });
        return answer({ id: 'f-1', removed: true });
      },
    );
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'Remove taxi.pdf' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove file' }));
    expect(await screen.findByText('Say why the file is removed.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Why is it removed/), {
      target: { value: 'Wrong receipt' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Remove file' }));
    await waitFor(() => expect(screen.queryByText('taxi.pdf')).toBeNull());
    expect(bodies).toEqual([{ id: 'f-1', reason: 'Wrong receipt' }]);
  });

  it('keeps the issued copy and the files of a decided record', async () => {
    server(
      () =>
        answer(
          files({
            items: [{ ...receipt, kind: 'issued' }],
            can_remove: false,
            keep_reason: 'This record is approved, so its files stay with it.',
          }),
        ),
      () => answer(null, 500),
    );
    show();
    expect(await screen.findByText(/As issued/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Remove/ })).toBeNull();
    expect(screen.getByText(/its files stay with it/)).toBeTruthy();
  });

  it('draws nothing for a reader when there are no files, and says why some are hidden', async () => {
    let body: unknown = files({ items: [], can_add: false });
    server(
      () => answer(body),
      () => answer(null, 500),
    );
    const { unmount, container } = show();
    await waitFor(() => expect(container.querySelector('section')).toBeNull());
    unmount();
    resetErpResourcesForTests();
    body = files({ items: [], can_add: false, refused: 'Your role does not show everything.' });
    show();
    expect(await screen.findByText('Your role does not show everything.')).toBeTruthy();
  });

  it('offers another try when the list cannot be read', async () => {
    let fail = true;
    server(
      () => (fail ? answer({ message: 'the server is busy' }, 429) : answer(files())),
      () => answer(null, 500),
    );
    show();
    expect(await screen.findByText(/Could not load the files/)).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('taxi.pdf')).toBeTruthy();
  });

  it('opens a picture in a tab and saves what a browser cannot show', async () => {
    const tab = { opener: window, location: { replace: vi.fn() }, close: vi.fn() };
    vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window);
    URL.createObjectURL = vi.fn(() => 'blob:x');
    URL.revokeObjectURL = vi.fn();
    server(
      () =>
        answer(
          files({
            items: [
              receipt,
              { ...receipt, id: 'f-2', file_name: 'a.xlsx', content_type: 'application/zip' },
            ],
          }),
        ),
      () => new Response(new Blob(['x']), { status: 200 }),
    );
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'taxi.pdf' }));
    await waitFor(() => expect(tab.location.replace).toHaveBeenCalledWith('blob:x'));
    expect(tab.opener).toBeNull();
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    fireEvent.click(screen.getByRole('button', { name: 'a.xlsx' }));
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    expect(window.open).toHaveBeenCalledTimes(1);
  });
});

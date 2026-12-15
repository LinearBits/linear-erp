import { afterEach, describe, expect, it, vi } from 'vitest';
import { uploadErpFile } from './client';
import { ErpApiError } from './http';
import { connectErpWorkspace, resetErpSession } from './session';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const stored = {
  key: 't-1/c-1/abc.pdf',
  url: '/api/v1/public/files/t-1/c-1/abc.pdf?sig=x',
  filename: 'bill.pdf',
  size: 3,
};

describe('uploadErpFile', () => {
  afterEach(() => {
    resetErpSession();
    vi.restoreAllMocks();
  });

  it('posts the file as multipart in the open workspace and reads the stored file', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: stored }));

    await expect(uploadErpFile(new Blob(['pdf']), 'bill.pdf')).resolves.toEqual(stored);

    expect(String(fetchSpy.mock.calls[0]?.[0])).toContain('/api/v1/files');
    const options = fetchSpy.mock.calls[0]?.[1];
    expect(options?.method).toBe('POST');
    expect(options?.credentials).toBe('include');
    const form = options?.body as FormData;
    expect(form).toBeInstanceOf(FormData);
    const file = form.get('file') as File;
    expect(file.name).toBe('bill.pdf');
    expect(file.size).toBe(3);
    const headers = options?.headers as Headers;
    expect(headers.get('X-Tenant-ID')).toBe('t-1');
    expect(headers.get('X-Company-ID')).toBe('c-1');
    // The browser writes the multipart Content-Type with its boundary, and
    // the files route stores no idempotency key.
    expect(headers.has('Content-Type')).toBe(false);
    expect(headers.has('Idempotency-Key')).toBe(false);
  });

  it('passes on why the server refused the file', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      jsonResponse({ error: { detail: 'this file type is not allowed', status: 422 } }, 422),
    );
    const failure = await uploadErpFile(new Blob(['x']), 'bill.exe').catch(
      (error: unknown) => error,
    );
    expect(failure).toBeInstanceOf(ErpApiError);
    expect((failure as ErpApiError).message).toBe('This file type is not allowed');
    expect((failure as ErpApiError).status).toBe(422);
  });

  it('needs an open workspace', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    await expect(uploadErpFile(new Blob(['x']), 'bill.pdf')).rejects.toThrow(
      'Open an ERP workspace first.',
    );
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

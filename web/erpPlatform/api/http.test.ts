import { afterEach, describe, expect, it, vi } from 'vitest';
import { sendJson } from './http';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('ERP JSON transport', () => {
  it.each(['', 'null', '<html>Proxy error</html>'])(
    'rejects an unusable success body (%j)',
    async (body) => {
      vi.stubGlobal(
        'fetch',
        vi.fn(async () => new Response(body)),
      );

      await expect(sendJson('/api/v1/entities/Customer')).rejects.toMatchObject({
        status: 502,
        code: 'invalid_response',
      });
    },
  );

  it('accepts an explicit no-content response', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(null, { status: 204 })),
    );

    await expect(sendJson('/api/v1/entities/Customer/1', { method: 'DELETE' })).resolves.toEqual({
      status: 204,
      data: null,
    });
  });

  it('keeps the status when an error response is plain text', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('Not found', { status: 404 })),
    );

    await expect(sendJson('/api/v1/entities/Customer/1')).rejects.toMatchObject({ status: 404 });
  });

  it('reports a network failure if the response is interrupted after headers', async () => {
    const body = new ReadableStream({
      start(controller) {
        controller.error(new TypeError('connection reset'));
      },
    });
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(body)),
    );

    await expect(sendJson('/api/v1/entities/Customer')).rejects.toMatchObject({ status: 0 });
  });
});

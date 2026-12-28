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

  it('parses a top-level RFC 7807 Problem without dropping details, fields, or request_id', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              type: 'https://linearbits.com/errors/validation_error',
              title: 'Unprocessable Entity',
              status: 422,
              detail: 'quantity must be positive',
              error: 'quantity must be positive',
              code: 'validation_error',
              details: { recount_required: true },
              fields: { quantity: 'must be > 0' },
              request_id: 'req-422',
            }),
            { status: 422, headers: { 'Content-Type': 'application/problem+json' } },
          ),
      ),
    );

    await expect(sendJson('/api/v1/entities/StockMove', { body: {} })).rejects.toMatchObject({
      status: 422,
      message: 'Quantity must be positive',
      code: 'validation_error',
      details: { recount_required: true },
      fields: { quantity: 'must be > 0' },
      requestId: 'req-422',
    });
  });

  it('parses a detail-only RFC 7807 Problem when error string is absent', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              title: 'Bad Request',
              detail: 'missing customer id',
              code: 'bad_request',
            }),
            { status: 400, headers: { 'Content-Type': 'application/problem+json' } },
          ),
      ),
    );

    await expect(sendJson('/api/v1/entities/SalesOrder', { body: {} })).rejects.toMatchObject({
      status: 400,
      message: 'Missing customer id',
      code: 'bad_request',
    });
  });
});

import { describe, expect, it } from 'vitest';
import { http, HttpResponse, useMswServer } from '@test/msw';

useMswServer(
  http.get('https://msw.linearbits.test/api/v1/erp/ping', () =>
    HttpResponse.json({ ok: true, suite: 'erp' }),
  ),
);

describe('MSW test server (ERP pilot)', () => {
  it('intercepts ERP API calls cleanly', async () => {
    const res = await fetch('https://msw.linearbits.test/api/v1/erp/ping');
    expect(res.ok).toBe(true);
    expect(await res.json()).toEqual({ ok: true, suite: 'erp' });
  });
});

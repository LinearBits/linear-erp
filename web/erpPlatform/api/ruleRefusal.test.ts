import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { sendJson } from './http';
import { ruleBehind, ruleRefusalIn } from './ruleRefusal';

const answer = (status: number, message: string, details?: unknown) =>
  vi.fn(
    async () =>
      new Response(JSON.stringify({ error: { code: 'validation_error', message, details } }), {
        status,
      }),
  );

async function refused(status: number, message: string, details?: unknown): Promise<unknown> {
  vi.stubGlobal('fetch', answer(status, message, details));
  return sendJson('/api/v1/entities/SalesOrder', { body: {} }).catch((err: unknown) => err);
}

const RULE = { rule: 'custom.big_orders', rule_title: 'Big orders' };
const FOUND = { key: 'custom.big_orders', title: 'Big orders' };
const MESSAGE = 'Orders over $5,000 need the store manager.';

describe('a rule behind a refusal', () => {
  // The store lives as long as the app: every sentence here is its own.
  beforeEach(() => refused(400, MESSAGE));
  afterEach(() => vi.unstubAllGlobals());

  it('is found by the sentence it said, alone or inside another', async () => {
    expect(ruleRefusalIn(MESSAGE)).toBeNull();
    await refused(422, MESSAGE, RULE);
    expect(ruleRefusalIn(MESSAGE)).toEqual(FOUND);
    expect(ruleRefusalIn(`2 orders could not be saved: ${MESSAGE}`)).toEqual(FOUND);
    expect(
      ruleRefusalIn('Orders over $5,000 need the store manager, so it stays a draft.'),
    ).toEqual(FOUND);
    expect(ruleRefusalIn('Something else went wrong.')).toBeNull();
  });

  it('is forgotten when something else says the same', async () => {
    await refused(422, MESSAGE, RULE);
    await refused(409, MESSAGE);
    expect(ruleRefusalIn(MESSAGE)).toBeNull();
  });

  it('is matched whole when it said only a word or two', async () => {
    await refused(422, 'Not allowed.', RULE);
    expect(ruleRefusalIn('Not allowed.')).toEqual(FOUND);
    expect(ruleRefusalIn('Not allowed. Ask an administrator.')).toBeNull();
  });

  it('keeps the words of a rule that could not run, unlike another server failure', async () => {
    const broken = 'Your company’s rule "Big orders" could not check this, so nothing was saved.';
    expect(await refused(503, broken, RULE)).toMatchObject({
      message: broken,
      status: 503,
      details: RULE,
    });
    expect(ruleRefusalIn(broken)).toEqual(FOUND);
    expect(await refused(503, 'pq: connection refused')).not.toMatchObject({
      message: expect.stringContaining('pq'),
    });
  });

  it('keeps the words of a top-level RFC 7807 503 rule refusal', async () => {
    const broken = 'Your company’s rule "Credit check" could not check this, so nothing was saved.';
    const rule = { rule: 'custom.credit_check', rule_title: 'Credit check' };
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              type: 'https://linearbits.com/errors/service_unavailable',
              title: 'Service Unavailable',
              status: 503,
              detail: broken,
              error: broken,
              code: 'rule_error',
              details: rule,
              request_id: 'req-503',
            }),
            { status: 503, headers: { 'Content-Type': 'application/problem+json' } },
          ),
      ),
    );
    const err = await sendJson('/api/v1/entities/SalesOrder', { body: {} }).catch(
      (caught: unknown) => caught,
    );
    expect(err).toMatchObject({
      message: broken,
      status: 503,
      code: 'rule_error',
      details: rule,
      requestId: 'req-503',
    });
    expect(ruleRefusalIn(broken)).toEqual({ key: 'custom.credit_check', title: 'Credit check' });
  });

  it('is only what names a rule and its title', () => {
    expect(ruleBehind(RULE)).toEqual(FOUND);
    expect(ruleBehind({ rule: 'custom.x', rule_title: '' })).toEqual({
      key: 'custom.x',
      title: 'custom.x',
    });
    expect(ruleBehind({ rule: 'min_length' })).toBeNull();
    expect(ruleBehind({ reason: 'approval_required' })).toBeNull();
    expect(ruleBehind(undefined)).toBeNull();
  });
});

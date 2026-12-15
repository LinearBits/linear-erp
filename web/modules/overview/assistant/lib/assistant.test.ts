import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  assistantError,
  byteLength,
  clipBytes,
  conversationFor,
  MAX_ANSWER_BYTES,
  MAX_MESSAGES,
  starterQuestions,
  stepDetail,
  type ChatTurn,
} from './assistant';

describe('conversationFor', () => {
  it('sends the answered exchanges and the question', () => {
    const history: ChatTurn[] = [
      { role: 'user', content: 'How much are we owed?' },
      { role: 'assistant', content: 'Customers owe 1,250.50.' },
    ];
    expect(conversationFor(history, 'By whom?')).toEqual([
      ...history,
      { role: 'user', content: 'By whom?' },
    ]);
    expect(conversationFor([], 'Hello')).toEqual([{ role: 'user', content: 'Hello' }]);
  });

  it('leaves the oldest exchanges out and starts with a question', () => {
    const history: ChatTurn[] = [];
    for (let i = 0; i < 30; i += 1) {
      history.push({ role: 'user', content: `q${i}` }, { role: 'assistant', content: `a${i}` });
    }
    const sent = conversationFor(history, 'last');
    expect(sent.length).toBeLessThanOrEqual(MAX_MESSAGES);
    expect(sent[0]).toEqual({ role: 'user', content: 'q11' });
    expect(sent[sent.length - 1]).toEqual({ role: 'user', content: 'last' });
    expect(sent.length % 2).toBe(1);
  });

  it('cuts an earlier answer to what the server takes back', () => {
    const long = 'س'.repeat(MAX_ANSWER_BYTES);
    const sent = conversationFor(
      [
        { role: 'user', content: 'q' },
        { role: 'assistant', content: long },
      ],
      'next',
    );
    const answer = sent[1]?.content ?? '';
    expect(byteLength(answer)).toBeLessThanOrEqual(MAX_ANSWER_BYTES);
    expect(answer).toBe('س'.repeat(MAX_ANSWER_BYTES / 2));
  });
});

describe('conversationFor and the size of the request', () => {
  it('drops the oldest exchanges once the conversation nears the body limit', () => {
    const long = 'a'.repeat(16 * 1024);
    const history: ChatTurn[] = [];
    for (let i = 0; i < 15; i += 1) {
      history.push(
        { role: 'user', content: `question ${i}` },
        { role: 'assistant', content: long },
      );
    }
    const sent = conversationFor(history, 'and now?');
    const bytes = sent.reduce((sum, turn) => sum + turn.content.length, 0);
    expect(bytes).toBeLessThanOrEqual(200 * 1024);
    expect(sent.length).toBeLessThan(history.length + 1);
    expect(sent[0]?.role).toBe('user');
    expect(sent.at(-1)).toEqual({ role: 'user', content: 'and now?' });
  });
});

describe('clipBytes', () => {
  it('counts bytes, not characters, and never splits one', () => {
    expect(byteLength('abc')).toBe(3);
    expect(byteLength('سلام')).toBe(8);
    expect(clipBytes('سلام', 5)).toBe('سل');
    expect(clipBytes('a😀b', 4)).toBe('a');
    expect(clipBytes('short', 100)).toBe('short');
  });
});

describe('starterQuestions', () => {
  it('offers questions only for the topics this person can ask about', () => {
    const topics = [
      { name: 'low_stock', title: 'Low stock' },
      { name: 'cash_forecast', title: 'Cash forecast' },
      { name: 'something_new', title: 'Something new' },
    ];
    expect(starterQuestions(topics)).toEqual([
      'Will we run short of cash in the next 13 weeks?',
      'What is running out of stock?',
    ]);
    expect(starterQuestions([])).toEqual([]);
    expect(
      starterQuestions(
        [
          'collections_worklist',
          'cash_forecast',
          'sales_analytics',
          'customer_insights',
          'low_stock',
        ].map((name) => ({ name, title: name })),
      ),
    ).toHaveLength(4);
  });
});

describe('stepDetail', () => {
  it('says what a lookup was asked for', () => {
    expect(
      stepDetail({
        tool: 'profit_and_loss',
        title: 'Profit and loss',
        ok: true,
        input: { date_from: '2026-11-01', date_to: '2026-11-30' },
      }),
    ).toBe('from 2026-11-01 · to 2026-11-30');
    expect(
      stepDetail({
        tool: 'low_stock',
        title: 'Low stock',
        ok: true,
        input: { limit: 20, by_product: true, some_new_input: 3, nested: { a: 1 } },
      }),
    ).toBe('first 20 · by product · some new input 3');
    expect(
      stepDetail({ tool: 'inventory_valuation', title: 'Inventory valuation', ok: true }),
    ).toBe('');
  });
});

describe('assistantError', () => {
  it('explains the refusals the server names', () => {
    const refusal = new ErpApiError('the AI model declined this request', 400, 'bad_request', {
      reason: 'refused',
    });
    expect(assistantError(refusal)).toMatch(/declined/);
    expect(
      assistantError(new ErpApiError('x', 400, 'bad_request', { reason: 'not_configured' })),
    ).toMatch(/not set up/);
    expect(assistantError(new ErpApiError('x', 403, 'forbidden', { reason: 'no_access' }))).toMatch(
      /no access/,
    );
    expect(assistantError(new ErpApiError('slow down', 429))).toMatch(/budget/);
  });

  it('falls back to the server message, then to a plain one', () => {
    expect(assistantError(new ErpApiError('AI service temporarily unavailable', 500))).toBe(
      'AI service temporarily unavailable',
    );
    expect(assistantError(null)).toBe('The assistant could not answer. Try again.');
  });
});

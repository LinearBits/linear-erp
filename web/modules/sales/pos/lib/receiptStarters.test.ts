import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { sampleReceiptHtml } from './receiptSample';
import { RECEIPT_TEMPLATE_STARTERS } from './receiptStarters';
import { RECEIPT_TEXT_CATEGORIES, RECEIPT_TEXTS } from './receiptTexts';

const money = (amount: number) => `EGP ${amount.toFixed(2)}`;
const starter = (id: string) => {
  const found = RECEIPT_TEMPLATE_STARTERS.find((item) => item.id === id);
  if (!found) throw new Error(id);
  return found.payload;
};

describe('receipt starters', () => {
  it('are complete, with one default and no name used twice', () => {
    const all = RECEIPT_TEMPLATE_STARTERS;
    expect(all.length).toBeGreaterThanOrEqual(10);
    expect(new Set(all.map((item) => item.payload.name)).size).toBe(all.length);
    expect(all.filter((item) => item.payload.is_default)).toHaveLength(1);
    for (const { id, payload } of all) {
      const texts = [payload.header_text, payload.footer_text, payload.promotional_message];
      expect(texts.join('\n'), id).not.toMatch(/\{\{|\[\[|\u2014/);
      expect(payload.header_text, `${id} keeps the company's name`).toBe('');
    }
  });

  it('print no rule about returns that the shop did not write', () => {
    for (const { id, payload } of RECEIPT_TEMPLATE_STARTERS) {
      const said = `${payload.footer_text} ${payload.promotional_message}`;
      expect(said, id).not.toMatch(/cannot be|not refunded|refund|every week|put it right/);
    }
  });

  it('draw what the switches say', () => {
    const shop = { name: 'Nile & Sons', taxId: '12-3', logo: 'https://example.com/a.png' };
    const full = sampleReceiptHtml(starter('standard-80mm'), shop, money);
    expect(full).toContain('Nile &#38; Sons');
    expect(full).toContain('Tax invoice');
    expect(full).toContain('EGP 712.50');
    expect(full).toMatch(/<img |class="bars"/);
    const stall = sampleReceiptHtml(starter('market-stall'), shop, money);
    expect(stall).toContain('paper-58');
    expect(stall).not.toMatch(/<img |class="bars"|Cashier|Walk-in/);
    const own = sampleReceiptHtml(
      { ...starter('market-stall'), header_text: '<b>Stall 4</b>' },
      shop,
      money,
    );
    expect(own).toContain('&#60;b&#62;Stall 4');
    expect(own).not.toContain('Nile');
  });
});

describe('receipt lines', () => {
  it('are complete and in a group', () => {
    const groups = new Set<string>(RECEIPT_TEXT_CATEGORIES.map((group) => group.id));
    expect(checkTemplatePack(RECEIPT_TEXTS)).toEqual([]);
    expect(RECEIPT_TEXTS.every((item) => groups.has(item.category ?? ''))).toBe(true);
  });
});

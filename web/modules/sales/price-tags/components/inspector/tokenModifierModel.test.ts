import { describe, expect, it } from 'vitest';
import { TOKEN_MODIFIERS } from '../../lib/tokenModifiers';
import { addModifier, targetToken } from './tokenModifierModel';

const help = (id: string) => {
  const found = TOKEN_MODIFIERS.find((entry) => entry.id === id);
  if (!found) throw new Error(`No modifier ${id}`);
  return found;
};

describe('targetToken', () => {
  const content = 'Hi {name} and {brand|title} {nope}';

  it('picks the field holding the cursor, or just closed by it', () => {
    expect(targetToken(content, 5)?.token).toBe('name');
    expect(targetToken(content, 9)?.token).toBe('name');
    expect(targetToken(content, 20)?.token).toBe('brand');
    expect(targetToken(content, 27)?.token).toBe('brand');
  });

  it('falls back to the field before the cursor, then the first one', () => {
    expect(targetToken(content, 12)?.token).toBe('name');
    expect(targetToken(content, content.length)?.token).toBe('brand');
    expect(targetToken(content, 0)?.token).toBe('name');
    expect(targetToken(content, 3)?.token).toBe('name');
  });

  it('finds nothing without a known field', () => {
    expect(targetToken('Just copy {nope}', 4)).toBeNull();
  });

  it('treats project variables as fields when they are given', () => {
    const variables = [{ key: 'campaign_2', value: 'Ramadan' }];
    expect(targetToken('Hi {campaign_2}', 4)).toBeNull();
    expect(targetToken('Hi {campaign_2}', 4, variables)?.token).toBe('campaign_2');
    expect(addModifier('Hi {campaign_2}!', 4, help('upper'), variables)).toEqual({
      content: 'Hi {campaign_2|upper}!',
      selectionStart: 21,
      selectionEnd: 21,
    });
  });
});

describe('addModifier', () => {
  it('appends a plain modifier and puts the cursor after the field', () => {
    const edit = addModifier('Hi {name}!', 5, help('upper'));
    expect(edit).toEqual({
      content: 'Hi {name|upper}!',
      selectionStart: 15,
      selectionEnd: 15,
    });
  });

  it('chains after existing modifiers', () => {
    expect(addModifier('{name|title}', 12, help('digits:arabic'))?.content).toBe(
      '{name|title|digits:arabic}',
    );
  });

  it('selects the argument placeholder to type over', () => {
    const edit = addModifier('{validUntil}', 12, help('plusDays'));
    expect(edit?.content).toBe('{validUntil|plusDays:7}');
    expect(edit?.content.slice(edit.selectionStart, edit.selectionEnd)).toBe('7');
    const text = addModifier('السعر {price}', 13, help('suffix'));
    expect(text?.content).toBe('السعر {price|suffix:text}');
    expect(text?.content.slice(text.selectionStart, text.selectionEnd)).toBe('text');
  });

  it('offers every cheat-sheet entry as a working modifier', () => {
    for (const entry of TOKEN_MODIFIERS) {
      const edit = addModifier('{name}', 0, entry);
      expect(edit?.content, entry.id).toBe(`{name|${entry.snippet}}`);
    }
  });

  it('clamps a stale cursor and refuses content without a field', () => {
    expect(addModifier('{sku}', 99, help('lower'))?.content).toBe('{sku|lower}');
    expect(addModifier('No fields here', 3, help('upper'))).toBeNull();
  });
});

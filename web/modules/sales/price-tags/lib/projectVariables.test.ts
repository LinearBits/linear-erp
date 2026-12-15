import { describe, expect, it } from 'vitest';
import type { LabelNodeShape, ProjectVariable, TextElement } from '../types';
import { DEFAULT_TEXT_STYLE } from './elementFactory';
import {
  MAX_VARIABLES,
  MAX_VARIABLE_VALUE_LENGTH,
  clampVariableValue,
  nextVariableKey,
  normalizeVariables,
  renameVariableInNodes,
  variableKeyProblem,
  variableUsage,
} from './projectVariables';

const campaign: ProjectVariable = { key: 'campaign', value: 'Ramadan' };

function text(id: string, content: string, hidden = false): TextElement {
  return {
    id,
    type: 'text',
    frame: { xMm: 0, yMm: 0, wMm: 40, hMm: 10 },
    content,
    style: { ...DEFAULT_TEXT_STYLE },
    hidden,
  };
}

function node(id: string, elements: TextElement[]): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: id,
      templateId: null,
      size: { widthMm: 60, heightMm: 40, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    },
  };
}

describe('variableKeyProblem', () => {
  it('accepts letters, digits and underscores up to 32 characters', () => {
    for (const key of ['a', 'campaign', 'Hotline2', 'branch_name', 'x'.repeat(32)])
      expect(variableKeyProblem(key), key).toBeNull();
  });

  it("explains keys that don't match the pattern", () => {
    expect(variableKeyProblem('')).toBe('Give the variable a name.');
    expect(variableKeyProblem('2for1')).toBe('Start the name with a letter from A to Z.');
    expect(variableKeyProblem('_hidden')).toBe('Start the name with a letter from A to Z.');
    expect(variableKeyProblem('end date')).toBe('Use only A–Z, digits and _, with no spaces.');
    expect(variableKeyProblem('hot-line')).toMatch(/A–Z, digits and _/);
    expect(variableKeyProblem('حملة')).toBe('Start the name with a letter from A to Z.');
    expect(variableKeyProblem('x'.repeat(33))).toBe('Keep the name to 32 characters or fewer.');
  });

  it('refuses built-in token names in any capitals', () => {
    expect(variableKeyProblem('price')).toBe('{price} is a built-in field, so pick another name.');
    expect(variableKeyProblem('VALIDUNTIL')).toBe(
      '{validUntil} is a built-in field, so pick another name.',
    );
    expect(variableKeyProblem('Store')).toMatch(/\{store\} is a built-in/);
  });

  it('keeps names unique ignoring capitals, except for the variable itself', () => {
    const variables = [campaign, { key: 'hotline', value: '19999' }];
    expect(variableKeyProblem('Campaign', variables)).toBe(
      'There is already a variable called “campaign”; capitals don’t make names different.',
    );
    expect(variableKeyProblem('Campaign', variables, 'campaign')).toBeNull();
    expect(variableKeyProblem('HOTLINE', variables, 'campaign')).toMatch(/“hotline”/);
    expect(variableKeyProblem('branch', variables)).toBeNull();
  });
});

describe('normalizeVariables', () => {
  it('leaves documents without variables alone', () => {
    expect(normalizeVariables(undefined)).toBeUndefined();
    expect(normalizeVariables({ campaign: 'Ramadan' })).toBeUndefined();
    expect(normalizeVariables([])).toBeUndefined();
  });

  it('drops invalid, built-in and repeated keys and keeps the order', () => {
    expect(
      normalizeVariables([
        { key: 'hotline', value: '19999' },
        { key: 'bad key', value: 'x' },
        { key: 'price', value: '9' },
        null,
        'campaign',
        { value: 'no key' },
        { key: 12, value: 'numeric key' },
        { key: 'HOTLINE', value: 'duplicate' },
        { key: 'campaign', value: 'Ramadan' },
      ]),
    ).toEqual([
      { key: 'hotline', value: '19999' },
      { key: 'campaign', value: 'Ramadan' },
    ]);
  });

  it('repairs values and caps the list', () => {
    expect(
      normalizeVariables([
        { key: 'year', value: 2026 },
        { key: 'empty' },
        { key: 'odd', value: { nested: true } },
        { key: 'long', value: 'x'.repeat(MAX_VARIABLE_VALUE_LENGTH + 20) },
      ]),
    ).toEqual([
      { key: 'year', value: '2026' },
      { key: 'empty', value: '' },
      { key: 'odd', value: '' },
      { key: 'long', value: 'x'.repeat(MAX_VARIABLE_VALUE_LENGTH) },
    ]);
    const many = Array.from({ length: MAX_VARIABLES + 5 }, (_, index) => ({
      key: `v${index}`,
      value: String(index),
    }));
    const kept = normalizeVariables(many);
    expect(kept).toHaveLength(MAX_VARIABLES);
    expect(kept?.[MAX_VARIABLES - 1]!.key).toBe(`v${MAX_VARIABLES - 1}`);
  });

  it('never splits an emoji when clamping', () => {
    const value = `${'a'.repeat(MAX_VARIABLE_VALUE_LENGTH - 1)}😀😀`;
    expect(clampVariableValue(value)).toBe(`${'a'.repeat(MAX_VARIABLE_VALUE_LENGTH - 1)}😀`);
    expect(clampVariableValue('short')).toBe('short');
  });
});

describe('nextVariableKey', () => {
  it('numbers new variables past the ones already taken', () => {
    expect(nextVariableKey()).toBe('variable1');
    expect(nextVariableKey([campaign])).toBe('variable2');
    expect(
      nextVariableKey([
        { key: 'Variable2', value: '' },
        { key: 'variable3', value: '' },
      ]),
    ).toBe('variable4');
  });
});

describe('variableUsage', () => {
  it('counts text elements per variable, hidden ones and modifiers included', () => {
    const nodes = [
      node('a', [text('t1', '{campaign} {campaign|upper}'), text('t2', 'Call {hotline}', true)]),
      node('b', [text('t3', '{campaign|prefix:Ends }'), text('t4', '{name}')]),
    ];
    const usage = variableUsage(nodes, [
      campaign,
      { key: 'hotline', value: '' },
      { key: 'branch', value: '' },
    ]);
    expect(Object.fromEntries(usage)).toEqual({
      campaign: 2,
      hotline: 1,
      branch: 0,
    });
  });
});

describe('renameVariableInNodes', () => {
  it('rewrites every use with its modifiers and keeps untouched nodes', () => {
    const untouched = node('b', [text('t3', '{campaignName} {name}')]);
    const nodes = [
      node('a', [text('t1', '{campaign|upper} · {campaign}'), text('t2', '{price}')]),
      untouched,
    ];
    const renamed = renameVariableInNodes(nodes, 'campaign', 'promo');
    expect(renamed[1]).toBe(untouched);
    expect(
      renamed[0]!.data.elements.map((element) => element.type === 'text' && element.content),
    ).toEqual(['{promo|upper} · {promo}', '{price}']);
    expect(renamed[0]!.data.elements[1]).toBe(nodes[0]!.data.elements[1]);
  });
});

import { describe, expect, it } from 'vitest';
import { defineBoard } from './board';
import { BLEED } from './puzzle';

const board = defineBoard({
  order: ['converter', 'world', 'formats', 'relative', 'code'],
  labels: { converter: 'Start with a moment' },
  accents: { world: '#10b981', formats: '#8b5cf6', relative: '#f59e0b', code: '#f43f5e' },
  heights: { converter: 330, world: 310 },
});

describe('defineBoard', () => {
  it('plugs the desktop pieces into the anchor, then chains them rightward', () => {
    expect(board.connections(false)).toEqual([
      {
        id: 'world',
        source: 'converter',
        target: 'world',
        sourceSide: 'right',
        sourceOffset: 110,
        targetSide: 'left',
        targetOffset: 110,
        accent: '#10b981',
      },
      {
        id: 'formats',
        source: 'converter',
        target: 'formats',
        sourceSide: 'bottom',
        sourceOffset: 140,
        targetSide: 'top',
        targetOffset: 140,
        accent: '#8b5cf6',
      },
      expect.objectContaining({ source: 'formats', target: 'relative', sourceSide: 'right' }),
      expect.objectContaining({ source: 'relative', target: 'code', sourceOffset: 150 }),
    ]);
  });

  it('stacks the compact pieces in one strip', () => {
    const compact = board.connections(true);
    expect(compact.map(({ source, target }) => `${source}>${target}`)).toEqual([
      'converter>world',
      'world>formats',
      'formats>relative',
      'relative>code',
    ]);
    expect(compact.every((c) => c.sourceSide === 'bottom' && c.sourceOffset === 175)).toBe(true);
  });

  it('docks beside the anchor by its width and below it by its height', () => {
    const [beside, below] = board.connections(false);
    expect(board.dockDelta(beside!, false, undefined)).toEqual({ dx: 820, dy: 0 });
    expect(board.dockDelta(below!, false, undefined)).toEqual({ dx: 0, dy: 330 });
    expect(board.dockDelta(below!, false, 400 + BLEED * 2)).toEqual({ dx: 0, dy: 400 });
    expect(board.cardWidth('world', false)).toBe(410);
    expect(board.cardWidth('converter', true)).toBe(350);
  });

  it('lays out the starting pieces in order with labels and accent fallbacks', () => {
    const nodes = board.createFlowNodes(false);
    expect(nodes.map((node) => node.id)).toEqual([
      'converter',
      'world',
      'formats',
      'relative',
      'code',
    ]);
    expect(nodes[0]).toMatchObject({
      position: { x: 20, y: 20 },
      data: { label: 'Start with a moment', accent: 'var(--accent)' },
    });
    expect(nodes[1]?.data.label).toBe('world');
    expect(board.createFlowNodes(true)[4]?.position).toEqual({ x: -10, y: 1760 });
    expect(board.scatter(false)['relative']).toEqual({ x: 20, y: 130 });
  });

  it('gives each piece a tab or socket on the sides its connections use', () => {
    const { joints, handles } = board.chromeFor(
      'formats',
      board.connections(false),
      { formats: true },
      'relative',
      false,
    );
    expect(joints).toEqual([
      { side: 'top', offset: 140, kind: 'socket', accent: '#8b5cf6', state: 'locked' },
      { side: 'right', offset: 150, kind: 'tab', accent: '#f59e0b', state: 'hot' },
    ]);
    expect(handles[1]?.style).toEqual({ left: BLEED + 410, top: BLEED + 150 });
  });
});

import { describe, expect, it, vi } from 'vitest';
import { defineBoard } from '../shared/board';
import { epochCommands, type EpochCommandContext } from './epoch-commands';

const board = defineBoard({
  order: ['converter', 'world', 'formats', 'relative', 'code'],
  labels: { converter: 'Start with a moment' },
  accents: {},
  heights: {},
});

function context(overrides: Partial<EpochCommandContext> = {}): EpochCommandContext {
  return {
    board,
    live: true,
    iso: '2026-01-01T00:00:00.000Z',
    zones: [{ id: 'Asia/Tokyo', city: 'Tokyo', country: 'Japan' }],
    allDocked: true,
    compact: false,
    setCurrent: vi.fn(),
    toggleLive: vi.fn(),
    startOfDay: vi.fn(),
    shiftMoment: vi.fn(),
    copy: vi.fn(),
    copySummary: vi.fn(),
    shareMoment: vi.fn(),
    downloadIcs: vi.fn(),
    toggleAssembly: vi.fn(),
    openShortcuts: vi.fn(),
    setLanguage: vi.fn(),
    setZone: vi.fn(),
    openPanel: vi.fn(),
    focusCard: vi.fn(),
    ...overrides,
  };
}

const find = (commands: ReturnType<typeof epochCommands>, id: string) =>
  commands.find((command) => command.id === id);

describe('epochCommands', () => {
  it('names the live and assembly commands after the current state', () => {
    expect(find(epochCommands(context()), 'live')?.label).toBe('Pause live ticking');
    expect(find(epochCommands(context({ live: false })), 'live')?.label).toBe(
      'Resume live ticking',
    );
    expect(find(epochCommands(context({ allDocked: false })), 'assemble')?.label).toBe(
      'Assemble puzzle pieces',
    );
  });

  it('runs jumps, copies, zones and panels with their arguments', () => {
    const ctx = context();
    const commands = epochCommands(ctx);
    find(commands, 'plus-week')?.run();
    find(commands, 'minus-hour')?.run();
    find(commands, 'copy-iso')?.run();
    find(commands, 'zone-Asia/Tokyo')?.run();
    find(commands, 'panel-meeting')?.run();
    expect(ctx.shiftMoment).toHaveBeenNthCalledWith(1, 604800000);
    expect(ctx.shiftMoment).toHaveBeenNthCalledWith(2, -3600000);
    expect(ctx.copy).toHaveBeenCalledWith('2026-01-01T00:00:00.000Z', 'hero-iso');
    expect(ctx.setZone).toHaveBeenCalledWith('Asia/Tokyo');
    expect(ctx.openPanel).toHaveBeenCalledWith('meeting');
  });

  it('offers focus mode for every card on desktop only', () => {
    const ctx = context();
    const desktop = epochCommands(ctx).filter((command) => command.id.startsWith('focus-'));
    expect(desktop.map((command) => command.id)).toEqual([
      'focus-converter',
      'focus-world',
      'focus-formats',
      'focus-relative',
      'focus-code',
    ]);
    expect(desktop[0]?.label).toBe('Focus Start with a moment');
    desktop[1]?.run();
    expect(ctx.focusCard).toHaveBeenCalledWith('world');
    expect(epochCommands(context({ compact: true })).some((c) => c.id.startsWith('focus-'))).toBe(
      false,
    );
  });
});

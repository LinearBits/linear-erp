import { describe, expect, it, vi } from 'vitest';
import { defineBoard } from '../shared/board';
import { uuidCommands, type UuidCommandContext } from './uuid-commands';

const UUID = '0190a6a4-7b1c-7d3e-8f00-123456789abc';

const board = defineBoard({
  order: ['generator', 'inspect', 'formats', 'bulk', 'code'],
  labels: { bulk: 'Mint them in bulk' },
  accents: {},
  heights: {},
});

function context(overrides: Partial<UuidCommandContext> = {}): UuidCommandContext {
  return {
    board,
    current: UUID,
    allDocked: true,
    compact: false,
    mint: vi.fn(),
    chooseVersion: vi.fn(),
    copy: vi.fn(),
    copySummary: vi.fn(),
    shareUuid: vi.fn(),
    copyBulk: vi.fn(),
    downloadBulk: vi.fn(),
    toggleAssembly: vi.fn(),
    openShortcuts: vi.fn(),
    setLanguage: vi.fn(),
    openPanel: vi.fn(),
    focusCard: vi.fn(),
    ...overrides,
  };
}

const find = (commands: ReturnType<typeof uuidCommands>, id: string) =>
  commands.find((command) => command.id === id);

describe('uuidCommands', () => {
  it('names each version, with Nil and Max capitalised', () => {
    const commands = uuidCommands(context());
    expect(find(commands, 'version-nil')?.label).toMatch(/^Switch to Nil — /);
    expect(find(commands, 'version-v7')?.label).toMatch(/^Switch to v7 — /);
  });

  it('copies each shape of the current identifier and downloads the batch', () => {
    const ctx = context();
    const commands = uuidCommands(ctx);
    find(commands, 'copy-urn')?.run();
    find(commands, 'copy-compact')?.run();
    find(commands, 'bulk-csv')?.run();
    find(commands, 'version-v4')?.run();
    expect(ctx.copy).toHaveBeenNthCalledWith(1, `urn:uuid:${UUID}`, 'q-urn');
    expect(ctx.copy).toHaveBeenNthCalledWith(2, UUID.replace(/-/g, ''), 'q-compact');
    expect(ctx.downloadBulk).toHaveBeenCalledWith('csv');
    expect(ctx.chooseVersion).toHaveBeenCalledWith('v4');
  });

  it('offers focus mode on desktop only', () => {
    expect(find(uuidCommands(context()), 'focus-bulk')?.label).toBe('Focus Mint them in bulk');
    expect(find(uuidCommands(context({ compact: true })), 'focus-bulk')).toBeUndefined();
  });
});

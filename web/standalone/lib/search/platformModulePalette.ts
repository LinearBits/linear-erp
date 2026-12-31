import { useCallback, useSyncExternalStore } from 'react';
import { createRuntimeToken, type AppRuntime } from '../runtime/appRuntimeTypes';
import { currentAppRuntime } from '../runtime/currentAppRuntime';
import { useAppRuntime } from '../runtime/RuntimeContext';

export interface PlatformPaletteCommand {
  readonly id: string;
  readonly label: string;
  readonly hint?: string | undefined;
  readonly keywords?: readonly string[] | undefined;
  readonly run: () => void;
}

const EMPTY_COMMANDS: readonly PlatformPaletteCommand[] = [];

interface PlatformPaletteState {
  commands: readonly PlatformPaletteCommand[];
  listeners: Set<() => void>;
}

const PLATFORM_PALETTE_TOKEN = createRuntimeToken<PlatformPaletteState>('platformModulePalette');

function getPaletteState(runtime: AppRuntime): PlatformPaletteState {
  return runtime.get(PLATFORM_PALETTE_TOKEN, (rt) => {
    const state: PlatformPaletteState = {
      commands: EMPTY_COMMANDS,
      listeners: new Set(),
    };
    rt.onAccountReset(() => {
      state.commands = EMPTY_COMMANDS;
      for (const listener of [...state.listeners]) listener();
    });
    return state;
  });
}

export function setPlatformPaletteCommands(
  next: readonly PlatformPaletteCommand[],
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const state = getPaletteState(runtime);
  state.commands = next;
  for (const listener of [...state.listeners]) listener();
}

export function clearPlatformPaletteCommands(runtime: AppRuntime = currentAppRuntime()): void {
  const state = getPaletteState(runtime);
  if (state.commands.length === 0) return;
  state.commands = EMPTY_COMMANDS;
  for (const listener of [...state.listeners]) listener();
}

export function usePlatformPaletteCommands(): readonly PlatformPaletteCommand[] {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => {
      const state = getPaletteState(runtime);
      state.listeners.add(listener);
      return () => {
        state.listeners.delete(listener);
      };
    },
    [runtime],
  );
  const getSnapshot = useCallback(() => getPaletteState(runtime).commands, [runtime]);
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}

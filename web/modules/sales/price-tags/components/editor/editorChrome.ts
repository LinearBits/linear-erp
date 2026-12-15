export type ShortcutPlatform = 'mac' | 'other';

export function detectShortcutPlatform(): ShortcutPlatform {
  if (typeof navigator === 'undefined') return 'mac';
  const nav = navigator as Navigator & {
    userAgentData?: { platform?: string | undefined } | undefined;
  };
  const platform = nav.userAgentData?.platform || nav.platform || nav.userAgent || '';
  return /mac|iphone|ipad|ipod/i.test(platform) ? 'mac' : 'other';
}

const MODIFIER_ORDER = ['ctrl', 'alt', 'shift', 'mod'] as const;
type Modifier = (typeof MODIFIER_ORDER)[number];

const MAC_MODIFIERS: Record<Modifier, string> = {
  ctrl: '⌃',
  alt: '⌥',
  shift: '⇧',
  mod: '⌘',
};

const OTHER_MODIFIERS: Record<Modifier, string> = {
  ctrl: 'Ctrl',
  alt: 'Alt',
  shift: 'Shift',
  mod: 'Ctrl',
};

const ARIA_ORDER: readonly Modifier[] = ['mod', 'ctrl', 'alt', 'shift'];

const ARIA_MODIFIERS: Record<ShortcutPlatform, Record<Modifier, string>> = {
  mac: { ctrl: 'Control', alt: 'Alt', shift: 'Shift', mod: 'Meta' },
  other: { ctrl: 'Control', alt: 'Alt', shift: 'Shift', mod: 'Control' },
};

const KEY_LABELS: Record<string, { mac: string; other: string }> = {
  esc: { mac: 'Esc', other: 'Esc' },
  del: { mac: '⌫', other: 'Del' },
  delete: { mac: '⌫', other: 'Del' },
  enter: { mac: '↵', other: 'Enter' },
  space: { mac: 'Space', other: 'Space' },
  tab: { mac: 'Tab', other: 'Tab' },
  f2: { mac: 'F2', other: 'F2' },
  arrows: { mac: '↑↓←→', other: '↑↓←→' },
  drag: { mac: 'Drag', other: 'Drag' },
  up: { mac: '↑', other: '↑' },
  down: { mac: '↓', other: '↓' },
  left: { mac: '←', other: '←' },
  right: { mac: '→', other: '→' },
  plus: { mac: '+', other: '+' },
  minus: { mac: '−', other: '−' },
  pageup: { mac: 'Page Up', other: 'Page Up' },
  pagedown: { mac: 'Page Down', other: 'Page Down' },
};

const ARIA_KEYS: Record<string, string> = {
  esc: 'Escape',
  del: 'Delete',
  delete: 'Delete',
  enter: 'Enter',
  space: 'Space',
  tab: 'Tab',
  f2: 'F2',
  up: 'ArrowUp',
  down: 'ArrowDown',
  left: 'ArrowLeft',
  right: 'ArrowRight',
  // "+" separates keys, so the plus key has a name of its own.
  plus: 'Plus',
  minus: '-',
  pageup: 'PageUp',
  pagedown: 'PageDown',
};

function parseCombo(combo: string): { modifiers: Modifier[]; key: string } {
  const parts = combo
    .toLowerCase()
    .split('+')
    .map((part) => part.trim())
    .filter(Boolean);
  const key = parts.pop() ?? '';
  const modifiers = MODIFIER_ORDER.filter((modifier) => parts.includes(modifier));
  return { modifiers, key };
}

/** "mod+shift+z" → "⇧⌘Z" on macOS, "Ctrl+Shift+Z" elsewhere. */
export function formatShortcut(combo: string, platform: ShortcutPlatform): string {
  const { modifiers, key } = parseCombo(combo);
  const keyLabel = KEY_LABELS[key]?.[platform] ?? key.toUpperCase();
  if (platform === 'mac') {
    return modifiers.map((modifier) => MAC_MODIFIERS[modifier]).join('') + keyLabel;
  }
  const ordered = ARIA_ORDER.filter((modifier) => modifiers.includes(modifier));
  return [...ordered.map((modifier) => OTHER_MODIFIERS[modifier]), keyLabel]
    .filter((part, index, all) => index === 0 || part !== all[index - 1])
    .join('+');
}

/** Value for the aria-keyshortcuts attribute, e.g. "Meta+Shift+Z". */
export function ariaKeyShortcut(combo: string, platform: ShortcutPlatform): string {
  const { modifiers, key } = parseCombo(combo);
  const keyName = ARIA_KEYS[key] ?? (key.length === 1 ? key.toUpperCase() : key);
  const ordered = ARIA_ORDER.filter((modifier) => modifiers.includes(modifier));
  const names = ordered.map((modifier) => ARIA_MODIFIERS[platform][modifier]);
  return [...new Set(names), keyName].join('+');
}

/**
 * The letter a shortcut was pressed with. Option on macOS turns C into "ç" and
 * non-Latin layouts type their own script, so those fall back to the key's
 * physical position.
 */
export function shortcutLetter(event: Pick<KeyboardEvent, 'key' | 'code'>) {
  const key = event.key.toLowerCase();
  if (/^[a-z]$/.test(key)) return key;
  const physical = /^Key([A-Z])$/.exec(event.code);
  return physical ? physical[1]!.toLowerCase() : key;
}

/**
 * The letter of a shortcut pressed without Alt. Option and AltGr type other
 * characters on purpose, so those presses keep the character they typed.
 */
export function commandLetter(event: Pick<KeyboardEvent, 'key' | 'code' | 'altKey'>): string {
  return event.altKey ? event.key.toLowerCase() : shortcutLetter(event);
}

/**
 * The browser's own print chord (⌘P on macOS, Ctrl+P elsewhere), whatever
 * script the layout types. Ctrl+P on a Mac is a text-field cursor key, so only
 * the platform's modifier counts.
 */
export function isPrintShortcut(
  event: Pick<KeyboardEvent, 'key' | 'code' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>,
  platform: ShortcutPlatform,
): boolean {
  if (commandLetter(event) !== 'p' || event.altKey || event.shiftKey) {
    return false;
  }
  return platform === 'mac' ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey;
}

/** The shortcut reference that both the dialog and the Project panel list. */
export const SHORTCUT_GROUPS: ReadonlyArray<{
  name: string;
  entries: ReadonlyArray<{ keys: readonly string[]; label: string }>;
}> = [
  {
    name: 'Studio',
    entries: [
      { keys: ['mod+k'], label: 'Quick actions' },
      { keys: ['mod+shift+f'], label: 'Find and replace' },
      { keys: ['mod+p'], label: 'Print' },
      { keys: ['?'], label: 'Shortcut reference' },
      { keys: ['f'], label: 'Focus mode' },
      { keys: ['esc'], label: 'Close or back out' },
    ],
  },
  {
    name: 'Edit',
    entries: [
      { keys: ['mod+z', 'mod+shift+z', 'mod+y'], label: 'Undo / redo' },
      { keys: ['mod+c', 'mod+x', 'mod+v'], label: 'Copy / cut / paste' },
      { keys: ['mod+alt+c', 'mod+alt+v'], label: 'Copy / paste style' },
      { keys: ['mod+d'], label: 'Duplicate' },
      { keys: ['mod+a'], label: 'Select all elements' },
      { keys: ['tab', 'shift+tab'], label: 'Cycle elements' },
      { keys: ['f2'], label: 'Rename in the Layers list' },
      { keys: ['del'], label: 'Delete selection' },
    ],
  },
  {
    name: 'Arrange',
    entries: [
      { keys: ['arrows'], label: 'Nudge 0.5 mm' },
      { keys: ['shift+arrows'], label: 'Nudge 5 mm' },
      { keys: ['mod+l'], label: 'Lock or unlock' },
      { keys: ['mod+shift+h'], label: 'Hide or show' },
      { keys: ['mod+]', 'mod+['], label: 'Bring to front / send to back' },
      { keys: ['alt+up', 'alt+down'], label: 'Bring forward / send backward' },
    ],
  },
  {
    name: 'Canvas',
    entries: [
      { keys: ['plus', 'minus'], label: 'Zoom in / out' },
      { keys: ['shift+0'], label: 'Zoom to 100%' },
      { keys: ['shift+1'], label: 'Fit all designs' },
      { keys: ['shift+2'], label: 'Zoom to selection' },
      { keys: ['mod+a'], label: 'Select all designs' },
      { keys: ['enter', 'f2'], label: 'Edit the focused design or text' },
    ],
  },
  {
    name: 'Drag on canvas',
    entries: [
      { keys: ['alt+drag'], label: 'Duplicate and move the copy' },
      { keys: ['shift+drag'], label: 'Move along one axis' },
      { keys: ['mod+drag'], label: 'Move or resize without snapping' },
      { keys: ['shift+drag'], label: 'Resize keeping proportions' },
      { keys: ['alt+drag'], label: 'Resize from the centre' },
      { keys: ['shift+drag'], label: 'Rotate in 15° steps' },
    ],
  },
  {
    name: 'Product list',
    entries: [
      { keys: ['x'], label: 'Select product' },
      { keys: ['shift+up', 'shift+down'], label: 'Extend selection' },
      { keys: ['mod+a'], label: 'Select all shown' },
      { keys: ['del'], label: 'Delete selected products' },
      { keys: ['plus', 'minus'], label: 'More / fewer print copies' },
      { keys: ['esc'], label: 'Collapse / clear selection' },
    ],
  },
];

export type EditorDeepLink = 'import' | 'export' | 'brand';

/** Reads `?open=import|export|brand` (contract 6); anything else is ignored. */
export function parseEditorDeepLink(search: string): EditorDeepLink | null {
  const value = new URLSearchParams(search).get('open');
  return value === 'import' || value === 'export' || value === 'brand' ? value : null;
}

/** Drops the `open` param but keeps any other query the page was given. */
export function stripEditorDeepLink(search: string): string {
  const params = new URLSearchParams(search);
  params.delete('open');
  const rest = params.toString();
  return rest ? `?${rest}` : '';
}

/** Left edge for a tooltip centred on `center` that must stay on screen. */
export function clampTooltipLeft(
  center: number,
  width: number,
  viewportWidth: number,
  margin = 8,
): number {
  const ideal = center - width / 2;
  const max = viewportWidth - margin - width;
  if (max < margin) return margin;
  return Math.min(Math.max(ideal, margin), max);
}

export type SaveState = 'saving' | 'saved' | 'failed' | 'paused';

/** The autosave debounce is 500 ms; settle slightly after it fires. */
export const SAVE_SETTLE_MS = 700;

export function saveStatusCopy(
  state: SaveState,
  savedTime: string | null,
): { label: string; detail: string } {
  if (state === 'saving') {
    return { label: 'Saving…', detail: 'Saving changes to this browser' };
  }
  if (state === 'failed') {
    return {
      label: 'Not saved',
      detail:
        "This browser's storage is full or blocked, so recent changes are not saved. Free up space or export a backup before closing the tab.",
    };
  }
  if (state === 'paused') {
    return {
      label: 'Saving paused',
      detail:
        'This project was changed or deleted in another tab, so changes made here are not saved. Choose Reload or Keep mine in the banner to carry on.',
    };
  }
  return {
    label: 'Saved',
    detail: savedTime
      ? `All changes saved in this browser at ${savedTime}`
      : 'All changes are saved in this browser',
  };
}

export interface RankableCommand {
  label: string;
  detail: string;
  keywords: string;
}

/**
 * Every query word must appear somewhere; label-prefix hits outrank
 * label-word hits, which outrank detail/keyword hits. Ties keep list order.
 */
export function rankCommands<T extends RankableCommand>(
  commands: readonly T[],
  query: string,
): T[] {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [...commands];
  const scored: Array<{ command: T; score: number; index: number }> = [];
  commands.forEach((command, index) => {
    const label = command.label.toLowerCase();
    const haystack = `${label} ${command.detail} ${command.keywords}`.toLowerCase();
    if (!words.every((word) => haystack.includes(word))) return;
    const first = words[0];
    const score = label.startsWith(first!)
      ? 0
      : label.split(/\s+/).some((word) => word.startsWith(first!))
        ? 1
        : label.includes(first!)
          ? 2
          : 3;
    scored.push({ command, score, index });
  });
  return scored
    .sort((a, b) => a.score - b.score || a.index - b.index)
    .map((entry) => entry.command);
}

export type CheckStatus = 'pass' | 'warning' | 'error';

const SEVERITY: Record<CheckStatus, number> = { error: 0, warning: 1, pass: 2 };

export function summarizeChecks(
  checks: ReadonlyArray<{ status: CheckStatus }>,
): Record<CheckStatus, number> {
  const counts: Record<CheckStatus, number> = { pass: 0, warning: 0, error: 0 };
  for (const check of checks) counts[check.status] += 1;
  return counts;
}

export function sortChecksBySeverity<T extends { status: CheckStatus }>(checks: readonly T[]): T[] {
  return checks
    .map((check, index) => ({ check, index }))
    .sort((a, b) => SEVERITY[a.check.status] - SEVERITY[b.check.status] || a.index - b.index)
    .map((entry) => entry.check);
}

export { countLabel as pluralize } from '@/lib/utils/plural';

export const MIRROR_LABEL = 'Mirror layout (RTL)';
export const MIRROR_DESCRIPTION =
  'Flip the design left to right for Arabic copy. Photos and codes move but are not flipped.';

/**
 * The controls that take focus back from a dialog or side panel opened from
 * Quick actions when nothing had focus before the palette opened.
 */
export const PALETTE_RETURN_FOCUS = {
  quickActions: '.toolbar [aria-label="Open quick actions"]',
  settings: '.toolbar [aria-label="Open project settings"]',
  export: '.toolbar [aria-label="Export design"]',
  preflight: '.toolbar [aria-label="Run campaign preflight"]',
  createPanel: '.toolbar [aria-label="Open create panel"]',
  propertiesPanel: '.toolbar [aria-label="Open properties panel"]',
  importCsv: '.products-panel [aria-label="Import CSV"]',
  matchPhotos: '.products-panel [aria-label="Match photos…"]',
} as const;

/** The design being edited, else the only selected design, else none. */
export function activeDesignId(
  editingLabelId: string | null,
  nodes: ReadonlyArray<{ id: string; selected?: boolean | undefined }>,
): string | null {
  if (editingLabelId && nodes.some((node) => node.id === editingLabelId)) return editingLabelId;
  let found: string | null = null;
  for (const node of nodes) {
    if (!node.selected) continue;
    if (found) return null;
    found = node.id;
  }
  return found;
}

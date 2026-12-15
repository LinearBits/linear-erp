import type { Board } from '../shared/board';
import type { Command } from '../shared/CommandPalette';
import { CODE_LANGUAGES, type CodeLanguage } from '../shared/code-languages';
import { SIDEBAR_PANELS, type PanelId } from './Sidebar';
import type { ZoneEntry } from './useEpochWorkspace';

const HOUR = 3600000;
const DAY = 86400000;

export interface EpochCommandContext {
  readonly board: Board;
  readonly live: boolean;
  readonly iso: string;
  readonly zones: readonly ZoneEntry[];
  readonly allDocked: boolean;
  /** The phone strip has no focus mode. */
  readonly compact: boolean;
  readonly setCurrent: () => void;
  readonly toggleLive: () => void;
  readonly startOfDay: () => void;
  readonly shiftMoment: (amount: number) => void;
  readonly copy: (value: string, id: string) => void;
  readonly copySummary: () => void;
  readonly shareMoment: () => void;
  readonly downloadIcs: () => void;
  readonly toggleAssembly: () => void;
  readonly openShortcuts: () => void;
  readonly setLanguage: (language: CodeLanguage) => void;
  readonly setZone: (zone: string) => void;
  readonly openPanel: (panel: PanelId) => void;
  readonly focusCard: (id: string) => void;
}

/** Everything the epoch board's command palette can do, in palette order. */
export function epochCommands(context: EpochCommandContext): Command[] {
  const { shiftMoment } = context;
  const list: Command[] = [
    { id: 'now', group: 'Time', label: 'Jump to now', hint: 'N', run: context.setCurrent },
    {
      id: 'live',
      group: 'Time',
      label: context.live ? 'Pause live ticking' : 'Resume live ticking',
      hint: 'L',
      run: context.toggleLive,
    },
    { id: 'start-of-day', group: 'Time', label: 'Jump to start of day', run: context.startOfDay },
    { id: 'plus-hour', group: 'Time', label: 'Jump forward 1 hour', run: () => shiftMoment(HOUR) },
    { id: 'minus-hour', group: 'Time', label: 'Jump back 1 hour', run: () => shiftMoment(-HOUR) },
    { id: 'plus-day', group: 'Time', label: 'Jump forward 1 day', run: () => shiftMoment(DAY) },
    { id: 'minus-day', group: 'Time', label: 'Jump back 1 day', run: () => shiftMoment(-DAY) },
    {
      id: 'plus-week',
      group: 'Time',
      label: 'Jump forward 1 week',
      run: () => shiftMoment(7 * DAY),
    },
    {
      id: 'copy-iso',
      group: 'Copy',
      label: 'Copy ISO 8601',
      hint: 'C',
      run: () => context.copy(context.iso, 'hero-iso'),
    },
    {
      id: 'copy-summary',
      group: 'Copy',
      label: 'Copy full summary as text',
      run: context.copySummary,
    },
    { id: 'share', group: 'Copy', label: 'Copy shareable link', run: context.shareMoment },
    {
      id: 'ics',
      group: 'Export',
      label: 'Download .ics calendar event',
      run: context.downloadIcs,
    },
    {
      id: 'assemble',
      group: 'View',
      label: context.allDocked ? 'Scatter puzzle pieces' : 'Assemble puzzle pieces',
      hint: 'A',
      run: context.toggleAssembly,
    },
    {
      id: 'shortcuts',
      group: 'View',
      label: 'Show keyboard shortcuts',
      hint: '?',
      run: context.openShortcuts,
    },
    ...CODE_LANGUAGES.map((entry) => ({
      id: `lang-${entry}`,
      group: 'Code',
      label: `Switch snippet to ${entry}`,
      run: () => context.setLanguage(entry),
    })),
    ...context.zones.map((entry) => ({
      id: `zone-${entry.id}`,
      group: 'Zone',
      label: `Set primary zone to ${entry.city}`,
      run: () => context.setZone(entry.id),
    })),
    ...SIDEBAR_PANELS.map((panel) => ({
      id: `panel-${panel.id}`,
      group: 'Tools',
      label: `Open ${panel.label}`,
      run: () => context.openPanel(panel.id),
    })),
  ];
  if (!context.compact) {
    list.push(
      ...context.board.order.map((id) => ({
        id: `focus-${id}`,
        group: 'View',
        label: `Focus ${context.board.labels[id]}`,
        run: () => context.focusCard(id),
      })),
    );
  }
  return list;
}

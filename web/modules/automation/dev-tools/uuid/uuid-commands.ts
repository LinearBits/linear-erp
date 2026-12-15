import type { Board } from '../shared/board';
import type { Command } from '../shared/CommandPalette';
import { CODE_LANGUAGES, type CodeLanguage } from '../shared/code-languages';
import { SIDEBAR_PANELS, type PanelId } from './Sidebar';
import { VERSION_SUMMARY, VERSIONS, type UuidVersion } from './uuid-core';

export interface UuidCommandContext {
  readonly board: Board;
  readonly current: string;
  readonly allDocked: boolean;
  /** The phone strip has no focus mode. */
  readonly compact: boolean;
  readonly mint: () => void;
  readonly chooseVersion: (version: UuidVersion) => void;
  readonly copy: (value: string, id: string) => void;
  readonly copySummary: () => void;
  readonly shareUuid: () => void;
  readonly copyBulk: () => void;
  readonly downloadBulk: (kind: 'txt' | 'csv' | 'json') => void;
  readonly toggleAssembly: () => void;
  readonly openShortcuts: () => void;
  readonly setLanguage: (language: CodeLanguage) => void;
  readonly openPanel: (panel: PanelId) => void;
  readonly focusCard: (id: string) => void;
}

const versionName = (version: UuidVersion) =>
  version === 'nil' ? 'Nil' : version === 'max' ? 'Max' : version;

/** Everything the UUID board's command palette can do, in palette order. */
export function uuidCommands(context: UuidCommandContext): Command[] {
  const { current, copy, downloadBulk } = context;
  const list: Command[] = [
    { id: 'mint', group: 'Mint', label: 'Mint a new identifier', hint: 'N', run: context.mint },
    ...VERSIONS.map((entry) => ({
      id: `version-${entry}`,
      group: 'Mint',
      label: `Switch to ${versionName(entry)} — ${VERSION_SUMMARY[entry]}`,
      run: () => context.chooseVersion(entry),
    })),
    {
      id: 'copy-canonical',
      group: 'Copy',
      label: 'Copy canonical UUID',
      hint: 'C',
      run: () => copy(current, 'hero'),
    },
    {
      id: 'copy-upper',
      group: 'Copy',
      label: 'Copy uppercase',
      run: () => copy(current.toUpperCase(), 'q-upper'),
    },
    {
      id: 'copy-compact',
      group: 'Copy',
      label: 'Copy without hyphens',
      run: () => copy(current.replace(/-/g, ''), 'q-compact'),
    },
    {
      id: 'copy-braces',
      group: 'Copy',
      label: 'Copy with braces',
      run: () => copy(`{${current}}`, 'q-braces'),
    },
    {
      id: 'copy-urn',
      group: 'Copy',
      label: 'Copy as URN',
      run: () => copy(`urn:uuid:${current}`, 'q-urn'),
    },
    {
      id: 'copy-summary',
      group: 'Copy',
      label: 'Copy full summary as text',
      run: context.copySummary,
    },
    { id: 'share', group: 'Copy', label: 'Copy shareable link', run: context.shareUuid },
    { id: 'bulk-copy', group: 'Bulk', label: 'Copy the bulk batch', run: context.copyBulk },
    {
      id: 'bulk-txt',
      group: 'Bulk',
      label: 'Download bulk batch (.txt)',
      run: () => downloadBulk('txt'),
    },
    {
      id: 'bulk-csv',
      group: 'Bulk',
      label: 'Download bulk batch (.csv)',
      run: () => downloadBulk('csv'),
    },
    {
      id: 'bulk-json',
      group: 'Bulk',
      label: 'Download bulk batch (.json)',
      run: () => downloadBulk('json'),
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

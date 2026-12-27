import { useCallback, useMemo, useState, type ComponentType } from 'react';
import {
  CheckIcon,
  DicesIcon,
  FileTextIcon,
  KeyboardIcon,
  PuzzleIcon,
  SearchIcon,
} from 'lucide-react';
import { APP_SHELL, defineBoard, type BoardOrder } from '../shared/board';
import { CommandPalette } from '../shared/CommandPalette';
import { ShortcutsDialog } from '../shared/ShortcutsDialog';
import { BareFrame, type ToolFrame } from '../shared/frame';
import { ToolActions, ToolChip, ToolIconButton, ToolTextButton } from '../shared/ToolHeader';
import { useBoardKeys } from '../shared/keys';
import { PuzzleCanvas } from '../shared/PuzzleCanvas';
import { usePuzzleBoard } from '../shared/usePuzzleBoard';
import '../shared/puzzle.css';
import { BulkCard } from './BulkCard';
import { GeneratorCard } from './GeneratorCard';
import { Sidebar, type PanelId } from './Sidebar';
import { CodeCard, FormatsCard, InspectCard, type UuidCardProps } from './UuidCards';
import { uuidCommands } from './uuid-commands';
import { useUuidWorkspace } from './useUuidWorkspace';

const SHORTCUTS = [
  ['K', 'Command palette'],
  ['N', 'Mint a new identifier'],
  ['C', 'Copy canonical UUID'],
  ['A', 'Assemble / scatter puzzle'],
  ['← →', 'Cycle UUID version'],
  ['Double-click', 'Focus a card'],
  ['Esc', 'Exit focus / close panels'],
  ['?', 'Toggle this panel'],
] as const;

const NODE_ORDER = [
  'generator',
  'inspect',
  'formats',
  'bulk',
  'code',
] as const satisfies BoardOrder;

const BOARD = defineBoard({
  order: NODE_ORDER,
  labels: {
    generator: 'Mint an identifier',
    inspect: 'Read its anatomy',
    formats: 'Copy any shape',
    bulk: 'Mint them in bulk',
    code: 'Drop it into code',
  },
  accents: {
    generator: 'var(--accent)',
    inspect: 'var(--good)',
    formats: 'var(--accent)',
    bulk: 'var(--warn)',
    code: 'var(--bad)',
  },
  heights: {
    generator: 360,
    inspect: 340,
    formats: 300,
    bulk: 360,
    code: 330,
  },
});

const CARDS: Readonly<Record<string, ComponentType<UuidCardProps>>> = {
  generator: GeneratorCard,
  inspect: InspectCard,
  formats: FormatsCard,
  bulk: BulkCard,
  code: CodeCard,
};

export default function UuidWorkspace({ Frame = BareFrame }: { readonly Frame?: ToolFrame }) {
  const uuid = useUuidWorkspace();
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [activePanel, setActivePanel] = useState<PanelId | null>(null);
  const puzzle = usePuzzleBoard(BOARD, activePanel);
  const { allDocked, toggleAssembly, compactFlow, focusCard, focusedId, exitFocus } = puzzle;
  const { current, copied, copy, mint } = uuid;
  const { bulkLines, downloadBulk } = uuid.bulk;

  useBoardKeys({
    paletteOpen,
    shortcutsOpen,
    onEscape: () => {
      setShortcutsOpen(false);
      if (focusedId) exitFocus();
    },
    onToggleShortcuts: () => setShortcutsOpen((value) => !value),
    onTogglePalette: () => setPaletteOpen((value) => !value),
    onArrow: (direction) => uuid.cycleVersion(direction),
    letters: {
      n: () => mint(),
      c: () => copy(current, 'hero'),
      a: toggleAssembly,
    },
  });

  const openShortcuts = useCallback(() => setShortcutsOpen(true), []);
  const commands = useMemo(
    () =>
      uuidCommands({
        board: BOARD,
        current,
        allDocked,
        compact: compactFlow,
        mint: () => mint(),
        chooseVersion: uuid.chooseVersion,
        copy,
        copySummary: uuid.copySummary,
        shareUuid: uuid.shareUuid,
        copyBulk: () => copy(bulkLines.join('\n'), 'bulk-copy'),
        downloadBulk,
        toggleAssembly,
        openShortcuts,
        setLanguage: uuid.setLanguage,
        openPanel: setActivePanel,
        focusCard,
      }),
    [
      current,
      allDocked,
      compactFlow,
      mint,
      uuid.chooseVersion,
      copy,
      uuid.copySummary,
      uuid.shareUuid,
      bulkLines,
      downloadBulk,
      toggleAssembly,
      openShortcuts,
      uuid.setLanguage,
      focusCard,
    ],
  );

  const renderCard = (id: string) => {
    const Card = CARDS[id];
    return Card ? <Card uuid={uuid} onFocus={() => focusCard(id)} /> : null;
  };

  const headerActions = (
    <ToolActions>
      <ToolChip className="uuid-chip">{current.slice(0, 13)}…</ToolChip>
      <ToolIconButton
        label="Open command palette"
        title="Command palette (K)"
        keyshortcuts="K"
        onClick={() => setPaletteOpen(true)}
      >
        <SearchIcon size={16} />
      </ToolIconButton>
      <ToolIconButton
        label="Copy a text summary of this identifier"
        title="Copy summary"
        onClick={uuid.copySummary}
        className="max-[620px]:hidden"
      >
        {copied === 'summary' ? <CheckIcon size={16} /> : <FileTextIcon size={16} />}
      </ToolIconButton>
      <ToolIconButton
        label="Show keyboard shortcuts"
        title="Keyboard shortcuts (?)"
        keyshortcuts="Shift+?"
        onClick={() => setShortcutsOpen((value) => !value)}
        className="max-[620px]:hidden"
      >
        <KeyboardIcon size={16} />
      </ToolIconButton>
      <ToolIconButton
        label={allDocked ? 'Scatter the puzzle pieces' : 'Snap the puzzle back together'}
        title={allDocked ? 'Scatter pieces' : 'Assemble pieces'}
        onClick={toggleAssembly}
        keyshortcuts="A"
        tone={allDocked ? 'quiet' : 'accent'}
      >
        <PuzzleIcon size={16} />
      </ToolIconButton>
      <ToolTextButton className="mint-button" tone="accent" onClick={() => mint()} keyshortcuts="N">
        <DicesIcon size={14} />
        Mint
      </ToolTextButton>
    </ToolActions>
  );

  return (
    <Frame actions={headerActions}>
      <div className={`erp-dev-tools dt-puzzle uuid-app ${APP_SHELL}`}>
        <PuzzleCanvas
          puzzle={puzzle}
          label="uuidForge guided identifier canvas"
          renderCard={renderCard}
        />

        {!compactFlow && (
          <Sidebar
            current={current}
            onAdopt={uuid.adoptUuid}
            history={uuid.history}
            onClearHistory={uuid.clearHistory}
            activePanel={activePanel}
            onActivePanelChange={setActivePanel}
          />
        )}

        <CommandPalette
          open={paletteOpen}
          onClose={() => setPaletteOpen(false)}
          commands={commands}
        />

        <ShortcutsDialog
          open={shortcutsOpen}
          onClose={() => setShortcutsOpen(false)}
          shortcuts={SHORTCUTS}
        />
      </div>
    </Frame>
  );
}

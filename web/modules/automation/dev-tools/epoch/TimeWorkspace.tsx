import { useCallback, useMemo, useState, type ComponentType } from 'react';
import {
  CheckIcon,
  FileTextIcon,
  KeyboardIcon,
  PauseIcon,
  PlayIcon,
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
import { ConverterCard } from './ConverterCard';
import { CodeCard, FormatsCard, RelativeCard, WorldCard } from './EpochCards';
import { epochCommands } from './epoch-commands';
import { Sidebar, type PanelId } from './Sidebar';
import { useCountdowns } from './useCountdowns';
import { useEpochWorkspace, type EpochWorkspace } from './useEpochWorkspace';

const SHORTCUTS = [
  ['K', 'Command palette'],
  ['N', 'Jump to now'],
  ['L', 'Toggle live ticking'],
  ['C', 'Copy ISO 8601'],
  ['A', 'Assemble / scatter puzzle'],
  ['← →', 'Move ∓1 hour'],
  ['⇧ ← →', 'Move ∓1 day'],
  ['Double-click', 'Focus a card'],
  ['Esc', 'Exit focus / close panels'],
  ['?', 'Toggle this panel'],
] as const;

const NODE_ORDER = [
  'converter',
  'world',
  'formats',
  'relative',
  'code',
] as const satisfies BoardOrder;

const BOARD = defineBoard({
  order: NODE_ORDER,
  labels: {
    converter: 'Start with a moment',
    world: 'See it everywhere',
    formats: 'Copy what you need',
    relative: 'Move through time',
    code: 'Drop it into code',
  },
  accents: {
    converter: 'var(--accent)',
    world: 'var(--good)',
    formats: 'var(--accent)',
    relative: 'var(--warn)',
    code: 'var(--bad)',
  },
  heights: {
    converter: 330,
    world: 310,
    formats: 280,
    relative: 340,
    code: 310,
  },
});

const CARDS: Readonly<
  Record<string, ComponentType<{ epoch: EpochWorkspace; onFocus: () => void }>>
> = {
  converter: ConverterCard,
  world: WorldCard,
  formats: FormatsCard,
  relative: RelativeCard,
  code: CodeCard,
};

export default function TimeWorkspace({ Frame = BareFrame }: { readonly Frame?: ToolFrame }) {
  const epoch = useEpochWorkspace();
  const { countdowns, addCountdown, removeCountdown, toggleAlarm } = useCountdowns(epoch.now);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [activePanel, setActivePanel] = useState<PanelId | null>(null);
  const puzzle = usePuzzleBoard(BOARD, activePanel);
  const { allDocked, toggleAssembly, compactFlow, focusCard, focusedId, exitFocus } = puzzle;
  const { moment, live, iso, allZones, copy, shiftMoment } = epoch;

  useBoardKeys({
    paletteOpen,
    shortcutsOpen,
    onEscape: () => {
      setShortcutsOpen(false);
      if (focusedId) exitFocus();
    },
    onToggleShortcuts: () => setShortcutsOpen((value) => !value),
    onTogglePalette: () => setPaletteOpen((value) => !value),
    onArrow: (direction, shift) => shiftMoment(direction * (shift ? 86400000 : 3600000)),
    letters: {
      n: epoch.setCurrent,
      l: epoch.toggleLive,
      c: () => copy(new Date(moment).toISOString(), 'hero-iso'),
      a: toggleAssembly,
    },
  });

  const openShortcuts = useCallback(() => setShortcutsOpen(true), []);
  const commands = useMemo(
    () =>
      epochCommands({
        board: BOARD,
        live,
        iso,
        zones: allZones,
        allDocked,
        compact: compactFlow,
        setCurrent: epoch.setCurrent,
        toggleLive: epoch.toggleLive,
        startOfDay: epoch.startOfDay,
        shiftMoment,
        copy,
        copySummary: epoch.copySummary,
        shareMoment: epoch.shareMoment,
        downloadIcs: epoch.downloadIcs,
        toggleAssembly,
        openShortcuts,
        setLanguage: epoch.setLanguage,
        setZone: epoch.setZone,
        openPanel: setActivePanel,
        focusCard,
      }),
    [
      live,
      iso,
      allZones,
      allDocked,
      compactFlow,
      epoch.setCurrent,
      epoch.toggleLive,
      epoch.startOfDay,
      shiftMoment,
      copy,
      epoch.copySummary,
      epoch.shareMoment,
      epoch.downloadIcs,
      toggleAssembly,
      openShortcuts,
      epoch.setLanguage,
      epoch.setZone,
      focusCard,
    ],
  );

  const renderCard = (id: string) => {
    const Card = CARDS[id];
    return Card ? <Card epoch={epoch} onFocus={() => focusCard(id)} /> : null;
  };

  const headerActions = (
    <ToolActions>
      <ToolChip className="epoch-chip">{epoch.epochText}</ToolChip>
      <ToolIconButton
        label="Open command palette"
        title="Command palette (K)"
        keyshortcuts="K"
        onClick={() => setPaletteOpen(true)}
      >
        <SearchIcon size={16} />
      </ToolIconButton>
      <ToolIconButton
        label="Copy a text summary of this moment"
        title="Copy summary"
        onClick={epoch.copySummary}
        className="max-[620px]:hidden"
      >
        {epoch.copied === 'summary' ? <CheckIcon size={16} /> : <FileTextIcon size={16} />}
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
      <ToolTextButton
        className="live-button"
        tone={live ? 'live' : 'quiet'}
        onClick={epoch.toggleLive}
        keyshortcuts="L"
      >
        {live ? (
          <PauseIcon size={14} fill="currentColor" />
        ) : (
          <PlayIcon size={14} fill="currentColor" />
        )}
        {live ? 'Live' : 'Paused'}
      </ToolTextButton>
    </ToolActions>
  );

  return (
    <Frame actions={headerActions}>
      <div className={`erp-dev-tools dt-puzzle epoch-app ${APP_SHELL}`}>
        <PuzzleCanvas puzzle={puzzle} label="epocTime guided time canvas" renderCard={renderCard} />

        {!compactFlow && (
          <Sidebar
            moment={moment}
            now={epoch.now}
            zone={epoch.zone}
            allZones={allZones}
            onJumpTo={epoch.jumpToMoment}
            countdowns={countdowns}
            onAddCountdown={addCountdown}
            onRemoveCountdown={removeCountdown}
            onToggleAlarm={toggleAlarm}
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

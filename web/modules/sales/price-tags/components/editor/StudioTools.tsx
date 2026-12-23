import {
  Fragment,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import type { CSSProperties, JSX } from 'react';
import { SearchIcon, SearchXIcon } from 'lucide-react';
import { useModalDialog } from '../../hooks/useModalDialog';
import { designDisplayName, MINIMAP_HIDDEN_QUERY } from '../canvas/canvasChrome';
import { useCanvasPreferences } from '../canvas/canvasPreferences';
import { useProjectStore } from '../../store/projectStore';
import {
  activeDesignId,
  detectShortcutPlatform,
  formatShortcut,
  rankCommands,
} from './editorChrome';
import { editingSelection } from './selectionCommands';
import {
  paletteEscape,
  paletteReturnTarget,
  SECTION_ORDER,
  type DesignSelection,
} from './studioCommands';
import { useStudioCommands } from './useStudioCommands';
import './studioTools.css';

export { PreflightDialog } from './PreflightDialog';
export { ShortcutDialog } from './ShortcutDialog';

const PLATFORM = detectShortcutPlatform();

interface CommandPaletteProps {
  open: boolean;
  focusMode: boolean;
  onClose(): void;
  onOpenExport(): void;
  /** Absent where the design can't be copied (no designs, or no image clipboard). */
  onCopyDesignImage?: (() => void) | undefined;
  onPrintAlignmentTest(): void;
  /** Adds a blank product and opens it in the Products panel. */
  onAddProduct(): void;
  onOpenImport(): void;
  onOpenPhotoMatch(): void;
  onOpenTemplates(): void;
  onOpenPreflight(): void;
  onOpenShortcuts(): void;
  onOpenFind(): void;
  onOpenSettings?: (() => void) | undefined;
  onOpenProps(): void;
  onGoHome(): void;
  onToggleFocus(): void;
  onSetView(view: 'design' | 'sheet'): void;
  onOpenPanel(panel: 'create' | 'properties'): void;
  onShowLayers(): void;
}

export function CommandPalette({
  open,
  focusMode,
  onClose,
  onOpenExport,
  onCopyDesignImage,
  onPrintAlignmentTest,
  onAddProduct,
  onOpenImport,
  onOpenPhotoMatch,
  onOpenTemplates,
  onOpenPreflight,
  onOpenShortcuts,
  onOpenFind,
  onOpenSettings,
  onOpenProps,
  onGoHome,
  onToggleFocus,
  onSetView,
  onOpenPanel,
  onShowLayers,
}: CommandPaletteProps): JSX.Element | null {
  // ─── Drag-to-move state ───
  const [dragOffset, setDragOffset] = useState<{ x: number; y: number } | null>(null);
  const [dragPos, setDragPos] = useState<{ left: number; top: number } | null>(null);
  const isDragging = dragOffset !== null;

  const handleDragStart = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    // Only drag from the search bar chrome, not the input itself
    if ((event.target as HTMLElement).tagName === 'INPUT') return;
    const palette = event.currentTarget.closest<HTMLElement>('.command-palette');
    if (!palette) return;
    event.preventDefault();
    const rect = palette.getBoundingClientRect();
    setDragOffset({ x: event.clientX - rect.left, y: event.clientY - rect.top });
    setDragPos({ left: rect.left, top: rect.top });
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  }, []);

  const handleDragMove = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (!dragOffset) return;
      setDragPos({
        left: event.clientX - dragOffset.x,
        top: event.clientY - dragOffset.y,
      });
    },
    [dragOffset],
  );

  const handleDragEnd = useCallback(() => {
    setDragOffset(null);
  }, []);

  // Reset drag position when palette closes/opens
  useLayoutEffect(() => {
    if (!open) {
      setDragPos(null);
      setDragOffset(null);
    }
  }, [open]);

  const editingDesign = useProjectStore((state) => state.editingLabelId !== null);
  const hasProducts = useProjectStore((state) => state.productOrder.length > 0);
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const keyboardMoved = useRef(false);
  // The command that closed the palette; its dialog mounts after the palette
  // has handed focus back, and takes that element as its own return target.
  const handOff = useRef<string | null>(null);
  const dialogRef = useModalDialog<HTMLDivElement>(
    open,
    () => (paletteEscape(query) === 'clear' ? setQuery('') : onClose()),
    inputRef,
    () => (handOff.current ? paletteReturnTarget(handOff.current) : null),
  );
  const baseId = useId();
  const listId = `${baseId}-list`;
  const optionId = (index: number) => `${baseId}-option-${index}`;
  const mirrorTargetId = useProjectStore((state) =>
    activeDesignId(state.editingLabelId, state.nodes),
  );
  const mirrorTargetName = useProjectStore((state) => {
    const node = state.nodes.find((candidate) => candidate.id === mirrorTargetId);
    if (!node) return '';
    const product = node.data.productId ? state.products[node.data.productId] : undefined;
    return designDisplayName(node.data, product);
  });

  // The palette is modal, so the selection it acts on cannot change while open.
  const selection = useMemo(() => (open ? editingSelection() : null), [open]);
  const designs = useMemo<DesignSelection>(() => {
    const { nodes, editingLabelId } = useProjectStore.getState();
    const shown = open ? nodes : [];
    return {
      count: shown.length,
      selected: shown.filter((node) => node.selected).map((node) => node.id),
      editing: shown.some((node) => node.id === editingLabelId) ? editingLabelId : null,
    };
  }, [open]);
  const canvasPreferences = useCanvasPreferences();
  // Phones hide the minimap, so its toggle would do nothing there.
  const phoneLayout = useMemo(
    () => open && typeof window !== 'undefined' && window.matchMedia(MINIMAP_HIDDEN_QUERY).matches,
    [open],
  );

  const commands = useStudioCommands({
    focusMode,
    editingDesign,
    hasProducts,
    mirrorTargetId,
    mirrorTargetName,
    selection,
    designs,
    canvasPreferences,
    phoneLayout,
    onOpenExport,
    onCopyDesignImage,
    onPrintAlignmentTest,
    onAddProduct,
    onOpenImport,
    onOpenPhotoMatch,
    onOpenTemplates,
    onOpenPreflight,
    onOpenShortcuts,
    onOpenFind,
    onOpenSettings,
    onOpenProps,
    onGoHome,
    onToggleFocus,
    onSetView,
    onOpenPanel,
    onShowLayers,
  });

  const searching = query.trim().length > 0;
  const filtered = useMemo(() => {
    if (searching) return rankCommands(commands, query);
    return SECTION_ORDER.flatMap((section) =>
      commands.filter((command) => command.section === section),
    );
  }, [commands, query, searching]);

  // Before paint, so a reopened palette never shows or appends to the last query.
  useLayoutEffect(() => {
    if (!open) return;
    handOff.current = null;
    setQuery('');
    setActiveIndex(0);
  }, [open]);

  useEffect(() => setActiveIndex(0), [query]);

  useEffect(() => {
    if (!keyboardMoved.current) return;
    keyboardMoved.current = false;
    document
      .getElementById(`${baseId}-option-${activeIndex}`)
      ?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, baseId]);

  if (!open) return null;

  const run = (command: (typeof commands)[number]) => {
    if (command.blocked) return;
    handOff.current = command.returnFocus ?? null;
    onClose();
    command.run();
  };

  const move = (delta: number) => {
    keyboardMoved.current = true;
    setActiveIndex((index) =>
      filtered.length === 0 ? 0 : (index + delta + filtered.length) % filtered.length,
    );
  };

  const active = filtered[activeIndex];

  return (
    <div
      className={`dialog-backdrop command-palette__backdrop${isDragging ? ' is-dragging' : ''}`}
      onMouseDown={(event) => {
        if (!isDragging && event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className={`command-palette${isDragging ? ' is-dragging' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-label="Quick actions"
        tabIndex={-1}
        style={dragPos ? ({ left: dragPos.left, top: dragPos.top } as CSSProperties) : undefined}
      >
        <div
          className="command-palette__search"
          onPointerDown={handleDragStart}
          onPointerMove={handleDragMove}
          onPointerUp={handleDragEnd}
        >
          <SearchIcon size={18} aria-hidden="true" />
          <input
            ref={inputRef}
            value={query}
            placeholder="Search actions…"
            aria-label="Search actions"
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={active ? optionId(activeIndex) : undefined}
            autoComplete="off"
            spellCheck={false}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault();
                move(1);
              } else if (event.key === 'ArrowUp') {
                event.preventDefault();
                move(-1);
              } else if (event.key === 'Home' && filtered.length > 0) {
                event.preventDefault();
                keyboardMoved.current = true;
                setActiveIndex(0);
              } else if (event.key === 'End' && filtered.length > 0) {
                event.preventDefault();
                keyboardMoved.current = true;
                setActiveIndex(filtered.length - 1);
              } else if (event.key === 'Enter' && active) {
                event.preventDefault();
                run(active);
              } else if (event.key === 'Tab') {
                event.preventDefault();
              }
            }}
          />
          <kbd>{formatShortcut('mod+k', PLATFORM)}</kbd>
        </div>
        <div
          ref={listRef}
          id={listId}
          className="command-palette__list"
          role="listbox"
          aria-label="Actions"
        >
          {filtered.map((command, index) => {
            const Icon = command.icon;
            const heading =
              !searching && (index === 0 || filtered[index - 1]!.section !== command.section);
            return (
              <Fragment key={command.id}>
                {heading ? (
                  <div className="command-palette__section" role="presentation">
                    {command.section}
                  </div>
                ) : null}
                <button
                  type="button"
                  id={optionId(index)}
                  role="option"
                  tabIndex={-1}
                  aria-selected={index === activeIndex}
                  aria-disabled={command.blocked ? true : undefined}
                  className={`${index === activeIndex ? 'is-active' : ''}${
                    command.blocked ? ' is-disabled' : ''
                  }`}
                  onMouseMove={() => {
                    if (index !== activeIndex) setActiveIndex(index);
                  }}
                  onClick={() => run(command)}
                >
                  <span className="command-palette__icon" aria-hidden="true">
                    <Icon size={16} />
                  </span>
                  <span className="command-palette__text">
                    <strong>{command.label}</strong>
                    <small>{command.blocked ?? command.detail}</small>
                  </span>
                  {command.shortcut ? (
                    <kbd>{formatShortcut(command.shortcut, PLATFORM)}</kbd>
                  ) : null}
                </button>
              </Fragment>
            );
          })}
          {filtered.length === 0 ? (
            <div className="command-palette__empty" role="presentation">
              <span className="empty-state__icon" aria-hidden="true">
                <SearchXIcon size={18} />
              </span>
              <strong>No actions match “{query.trim()}”</strong>
              <span>Try “export”, “print” or “templates”.</span>
            </div>
          ) : null}
        </div>
        <footer className="command-palette__footer" aria-hidden="true">
          <span>
            <kbd>↑</kbd>
            <kbd>↓</kbd> Navigate
          </span>
          <span>
            <kbd>↵</kbd> Run
          </span>
          <span>
            <kbd>Esc</kbd> Close
          </span>
        </footer>
      </div>
    </div>
  );
}

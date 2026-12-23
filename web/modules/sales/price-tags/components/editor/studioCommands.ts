import {
  BringToFrontIcon,
  CopyPlusIcon,
  EyeIcon,
  EyeOffIcon,
  Grid3X3Icon,
  LocateFixedIcon,
  LockIcon,
  LockOpenIcon,
  MagnetIcon,
  MapIcon,
  MaximizeIcon,
  Maximize2Icon,
  Minimize2Icon,
  RotateCcwIcon,
  SendToBackIcon,
  Trash2Icon,
  type LucideIcon,
} from 'lucide-react';
import { canReceiveFocus } from '../../hooks/useModalDialog';
import { duplicateLabels } from '../../store/duplicateLabels';
import { useProjectStore } from '../../store/projectStore';
import { ZOOM_SELECTION_LABEL } from '../canvas/canvasChrome';
import { requestCanvasCommand, type CanvasCommand } from '../canvas/canvasFocus';
import {
  GRID_STYLE_LABELS,
  nextGridStyle,
  updateCanvasPreferences,
  type CanvasPreferences,
} from '../canvas/canvasPreferences';
import { lockedDeleteTitle } from '../inspector/inspectorMath';
import { PALETTE_RETURN_FOCUS } from './editorChrome';
import { stackEnds, type SelectionTarget } from './selectionCommands';

type CommandSection = 'Campaign' | 'Selection' | 'View' | 'Go to' | 'Help';

export const SECTION_ORDER: readonly CommandSection[] = [
  'Campaign',
  'Selection',
  'View',
  'Go to',
  'Help',
];

export interface StudioCommand {
  id: string;
  section: CommandSection;
  label: string;
  detail: string;
  keywords: string;
  shortcut?: string | undefined;
  icon: LucideIcon;
  /** Why the command cannot run right now; shown in place of the detail. */
  blocked?: string | null | undefined;
  run(): void;
  /**
   * For a command that opens a dialog or side panel: the control (a selector)
   * that takes focus back when it closes, if nothing had focus before the
   * palette opened. See paletteReturnTarget.
   */
  returnFocus?: string | undefined;
}

/**
 * Where a dialog opened from Quick actions hands focus back when nothing had
 * focus before: the command's own control if it is on screen, else the Quick
 * actions button standing in for the closed palette.
 */
export function paletteReturnTarget(
  selector: string,
  root: Pick<ParentNode, 'querySelector'> = document,
): HTMLElement | null {
  for (const candidate of [selector, PALETTE_RETURN_FOCUS.quickActions]) {
    const element = root.querySelector<HTMLElement>(candidate);
    if (element && canReceiveFocus(element)) return element;
  }
  return null;
}

/** The designs on the canvas when the palette opened. */
export interface DesignSelection {
  count: number;
  selected: readonly string[];
  /** The design being edited, which Zoom to selection frames when none is selected. */
  editing: string | null;
}

function theSelected(count: number, noun: string): string {
  return count === 1 ? `the selected ${noun}` : `the ${count} selected ${noun}s`;
}

/**
 * The element menu's duplicate, order, lock, hide and delete items. Duplicate
 * and Delete act on the selected designs when no element is selected, as ⌘D
 * and Delete do.
 */
export function arrangeCommands(
  selection: SelectionTarget | null,
  designs: DesignSelection,
): StudioCommand[] {
  const store = () => useProjectStore.getState();
  const nodeId = selection?.nodeId ?? null;
  const chosen = selection?.selected ?? [];
  const ids = chosen.map((element) => element.id);
  const duplicateDesigns = ids.length === 0 && designs.selected.length > 0;
  const deleteDesigns = duplicateDesigns && selection === null;
  const noElement = 'Select an element first';
  const nothingSelected = selection ? noElement : 'Select an element or design first';
  const elementBlocker = ids.length === 0 ? noElement : null;
  const { atFront, atBack } = stackEnds(selection);
  const allLocked = ids.length > 0 && chosen.every((entry) => entry.locked);
  const allHidden = ids.length > 0 && chosen.every((entry) => entry.hidden);
  const target = (verb: string, designTarget: boolean) =>
    ids.length > 0
      ? `${verb} ${theSelected(ids.length, 'element')}`
      : designTarget
        ? `${verb} ${theSelected(designs.selected.length, 'design')}`
        : `${verb} the selected elements or designs`;

  return [
    {
      id: 'duplicate',
      section: 'Selection',
      label: 'Duplicate',
      detail: target('Copy', duplicateDesigns),
      keywords: 'copy clone repeat twin',
      shortcut: 'mod+d',
      icon: CopyPlusIcon,
      blocked: ids.length > 0 || duplicateDesigns ? null : nothingSelected,
      run: () => {
        if (nodeId && ids.length > 0) store().duplicateElements(nodeId, ids);
        else duplicateLabels(designs.selected);
      },
    },
    {
      id: 'front',
      section: 'Selection',
      label: 'Bring to front',
      detail: 'Stack the selection above every other element',
      keywords: 'order arrange layer stack z-index top raise',
      shortcut: 'mod+]',
      icon: BringToFrontIcon,
      blocked: elementBlocker ?? (atFront ? 'Already at the front' : null),
      run: () => {
        if (nodeId) store().reorderElements(nodeId, ids, 'front');
      },
    },
    {
      id: 'back',
      section: 'Selection',
      label: 'Send to back',
      detail: 'Stack the selection below every other element',
      keywords: 'order arrange layer stack z-index bottom lower',
      shortcut: 'mod+[',
      icon: SendToBackIcon,
      blocked: elementBlocker ?? (atBack ? 'Already at the back' : null),
      run: () => {
        if (nodeId) store().reorderElements(nodeId, ids, 'back');
      },
    },
    {
      id: 'lock',
      section: 'Selection',
      label: allLocked ? 'Unlock' : 'Lock',
      detail: allLocked
        ? 'Make the selection editable on the canvas again'
        : 'Keep the selection from being moved, changed or deleted',
      keywords: 'lock unlock protect freeze',
      shortcut: 'mod+l',
      icon: allLocked ? LockOpenIcon : LockIcon,
      blocked: elementBlocker,
      run: () => {
        if (nodeId) store().toggleElementsLocked(nodeId, ids);
      },
    },
    {
      id: 'hide',
      section: 'Selection',
      label: allHidden ? 'Show' : 'Hide',
      detail: allHidden
        ? 'Show the selection on the label again'
        : 'Hide the selection from the label and every export',
      keywords: 'hide show visibility visible invisible',
      shortcut: 'mod+shift+h',
      icon: allHidden ? EyeIcon : EyeOffIcon,
      blocked: elementBlocker,
      run: () => {
        if (nodeId) store().toggleElementsHidden(nodeId, ids);
      },
    },
    {
      id: 'delete',
      section: 'Selection',
      label: 'Delete',
      detail: target('Remove', deleteDesigns),
      keywords: 'remove erase trash',
      shortcut: 'del',
      icon: Trash2Icon,
      blocked:
        ids.length > 0
          ? allLocked
            ? lockedDeleteTitle(ids.length)
            : null
          : deleteDesigns
            ? null
            : nothingSelected,
      run: () => {
        if (nodeId && ids.length > 0) store().removeElements(nodeId, ids);
        else if (deleteDesigns) store().deleteNodes([...designs.selected]);
      },
    },
  ];
}

/**
 * The canvas zoom bar and control strip as View commands. Each shows the
 * design canvas first, since the print sheet has neither.
 */
export function canvasViewCommands(
  designs: DesignSelection,
  preferences: CanvasPreferences,
  { minimap, onSetView }: { minimap: boolean; onSetView(view: 'design'): void },
): StudioCommand[] {
  const show = (command: CanvasCommand) => () => {
    onSetView('design');
    requestCanvasCommand(command);
  };
  const change = (update: (current: CanvasPreferences) => CanvasPreferences) => () => {
    onSetView('design');
    updateCanvasPreferences(update);
  };
  const grid = preferences.gridStyle;
  return [
    {
      id: 'fit-all',
      section: 'View',
      label: 'Fit all designs',
      detail: 'Zoom the canvas out to every design',
      keywords: 'zoom canvas overview whole viewport frame',
      shortcut: 'shift+1',
      icon: MaximizeIcon,
      blocked: designs.count === 0 ? 'No designs on the canvas yet' : null,
      run: show('fit-all'),
    },
    {
      id: 'zoom-selected',
      section: 'View',
      label: ZOOM_SELECTION_LABEL,
      detail: 'Frame the selected designs, or the one being edited',
      keywords: 'zoom focus fit selected designs viewport frame',
      shortcut: 'shift+2',
      icon: LocateFixedIcon,
      blocked:
        designs.selected.length === 0 && designs.editing === null
          ? 'Select a design to zoom to it'
          : null,
      run: show('zoom-selected'),
    },
    {
      id: 'zoom-100',
      section: 'View',
      label: 'Zoom to 100%',
      detail: 'Reset the canvas zoom',
      keywords: 'zoom reset actual size one hundred percent',
      shortcut: 'shift+0',
      icon: RotateCcwIcon,
      run: show('zoom-100'),
    },
    {
      id: 'grid',
      section: 'View',
      label: 'Change grid style',
      detail: `Canvas grid: ${GRID_STYLE_LABELS[grid]}. Next: ${GRID_STYLE_LABELS[nextGridStyle(grid)]}`,
      keywords: 'canvas grid dots lines background pattern hide show',
      icon: Grid3X3Icon,
      run: change((current) => ({
        ...current,
        gridStyle: nextGridStyle(current.gridStyle),
      })),
    },
    {
      id: 'snap',
      section: 'View',
      label: preferences.snapToGrid ? 'Turn off snap to grid' : 'Turn on snap to grid',
      detail: preferences.snapToGrid
        ? 'Move designs freely on the canvas'
        : 'Snap designs to the canvas grid',
      keywords: 'magnet align grid snapping designs',
      icon: MagnetIcon,
      run: change((current) => ({
        ...current,
        snapToGrid: !current.snapToGrid,
      })),
    },
    {
      id: 'compact-mode',
      section: 'View',
      label: preferences.compactMode ? 'Turn off compact mode' : 'Turn on compact mode',
      detail: preferences.compactMode
        ? 'Restore standard UI sizing and spacing'
        : 'Shrink the UI to fit more tools and designs on screen',
      keywords: 'compact dense small layout space tight',
      icon: preferences.compactMode ? Maximize2Icon : Minimize2Icon,
      run: change((current) => ({
        ...current,
        compactMode: !current.compactMode,
      })),
    },
    ...(minimap
      ? [
          {
            id: 'minimap',
            section: 'View' as const,
            label: preferences.showMinimap ? 'Hide minimap' : 'Show minimap',
            detail: 'The canvas overview in the corner',
            keywords: 'overview map navigator thumbnail',
            icon: MapIcon,
            run: change((current) => ({
              ...current,
              showMinimap: !current.showMinimap,
            })),
          },
        ]
      : []),
  ];
}

/** Escape clears a typed query first and closes the palette only once empty. */
export function paletteEscape(query: string): 'clear' | 'close' {
  return query ? 'clear' : 'close';
}
